package pike

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	"github.com/aws/aws-sdk-go-v2/service/iam/types"
)

// DefaultObservedWindow is the look-back used when --observed-window is not set.
const DefaultObservedWindow = 30 * 24 * time.Hour

const lastAccessedPollInterval = 2 * time.Second

// ObservedOptions controls the optional "observed usage" input of compare (#226).
// The zero value disables it. Observed usage only ever produces advice: it never
// changes the compare result.
type ObservedOptions struct {
	// Live reads last-accessed data from AWS for the roles the policy is attached to.
	Live bool
	// File reads a saved usage export instead (no AWS credentials needed).
	File string
	// Window is how far back usage counts as observed. Zero means DefaultObservedWindow.
	Window time.Duration
}

// Enabled reports whether any observed-usage source was requested.
func (o ObservedOptions) Enabled() bool {
	return o.Live || o.File != ""
}

// ParseObservedWindow parses values like "30d", "2w" or any time.ParseDuration string.
func ParseObservedWindow(s string) (time.Duration, error) {
	if s == "" {
		return DefaultObservedWindow, nil
	}

	if n, ok := strings.CutSuffix(s, "d"); ok {
		days, err := strconv.Atoi(n)
		if err != nil || days <= 0 {
			return 0, fmt.Errorf("invalid observed window %q", s)
		}

		return time.Duration(days) * 24 * time.Hour, nil
	}

	if n, ok := strings.CutSuffix(s, "w"); ok {
		weeks, err := strconv.Atoi(n)
		if err != nil || weeks <= 0 {
			return 0, fmt.Errorf("invalid observed window %q", s)
		}

		return time.Duration(weeks) * 7 * 24 * time.Hour, nil
	}

	d, err := time.ParseDuration(s)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("invalid observed window %q", s)
	}

	return d, nil
}

// ObservedUsage is what was seen being used. Actions are action-level
// ("s3:GetObject"). Services are service-level only ("s3"): the service was
// used but no action detail is available for it.
type ObservedUsage struct {
	Window   string   `json:"window,omitempty"`
	Actions  []string `json:"actions"`
	Services []string `json:"services,omitempty"`
}

// ObservedReport is the three-way split of required, granted and used.
type ObservedReport struct {
	// Missing: required by the IaC but not granted (a deploy will fail).
	Missing []string
	// RemoveCandidates: granted, neither required nor observed in use.
	RemoveCandidates []string
	// UnobservedWildcards: wildcard grants with no observed use under them.
	UnobservedWildcards []string
	// Drift: used but not explained by the IaC.
	Drift []string
	// DriftServices: services used (service-level data only) with no IaC permission in them.
	DriftServices []string
	// Escalation: drift actions that are escalation-class.
	Escalation []string
}

// grantedActions extracts the Allow actions from an IAM policy document.
func grantedActions(policy string) ([]string, error) {
	var doc struct {
		Statement json.RawMessage `json:"Statement"`
	}

	if err := json.Unmarshal([]byte(policy), &doc); err != nil {
		return nil, fmt.Errorf("parse policy: %w", err)
	}

	var statements []struct {
		Effect string `json:"Effect"`
		Action any    `json:"Action"`
	}

	if len(doc.Statement) > 0 && doc.Statement[0] == '{' {
		var one struct {
			Effect string `json:"Effect"`
			Action any    `json:"Action"`
		}

		if err := json.Unmarshal(doc.Statement, &one); err != nil {
			return nil, fmt.Errorf("parse policy statement: %w", err)
		}

		statements = append(statements, one)
	} else if err := json.Unmarshal(doc.Statement, &statements); err != nil {
		return nil, fmt.Errorf("parse policy statements: %w", err)
	}

	var actions []string

	for _, s := range statements {
		if s.Effect != "Allow" {
			continue
		}

		switch a := s.Action.(type) {
		case string:
			actions = append(actions, a)
		case []any:
			for _, v := range a {
				if str, ok := v.(string); ok {
					actions = append(actions, str)
				}
			}
		}
	}

	return Unique(actions), nil
}

// actionMatches reports whether an IAM action pattern (which may contain * and ?)
// matches a concrete action. IAM matching is case-insensitive.
func actionMatches(pattern string, action string) bool {
	ok, err := path.Match(strings.ToLower(pattern), strings.ToLower(action))

	return err == nil && ok
}

func isWildcard(action string) bool {
	return strings.ContainsAny(action, "*?")
}

func serviceOf(action string) string {
	svc, _, _ := strings.Cut(action, ":")

	return strings.ToLower(svc)
}

func anyMatches(patterns []string, action string) bool {
	for _, p := range patterns {
		if actionMatches(p, action) {
			return true
		}
	}

	return false
}

// ClassifyObserved splits required (IaC), granted (deployed policy actions) and
// observed usage into review classes. Everything but Missing is advice: absence
// of observed use means "not observed in the window", not "unused".
func ClassifyObserved(required []string, granted []string, used ObservedUsage) ObservedReport {
	var report ObservedReport

	required = Unique(required)
	usedServices := map[string]bool{}

	for _, s := range used.Services {
		usedServices[strings.ToLower(s)] = true
	}

	for _, a := range used.Actions {
		usedServices[serviceOf(a)] = true
	}

	requiredServices := map[string]bool{}

	for _, r := range required {
		requiredServices[serviceOf(r)] = true

		if !anyMatches(granted, r) {
			report.Missing = append(report.Missing, r)
		}
	}

	for _, g := range granted {
		if isWildcard(g) {
			if !wildcardHasUse(g, required, used, usedServices) {
				report.UnobservedWildcards = append(report.UnobservedWildcards, g)
			}

			continue
		}

		if Contains(required, g) || Contains(used.Actions, g) || usedServices[serviceOf(g)] && !serviceHasActionData(g, used) {
			continue
		}

		report.RemoveCandidates = append(report.RemoveCandidates, g)
	}

	for _, u := range Unique(used.Actions) {
		if !anyMatches(required, u) && !Contains(required, u) {
			report.Drift = append(report.Drift, u)
		}
	}

	for svc := range usedServices {
		if !requiredServices[svc] && !serviceInActions(svc, used.Actions) {
			report.DriftServices = append(report.DriftServices, svc)
		}
	}

	sort.Strings(report.DriftServices)

	report.Escalation = escalationIn(report.Drift)

	return report
}

// serviceHasActionData is true when the observed data has action-level entries
// for the action's service, so a missing action there really was not observed.
func serviceHasActionData(action string, used ObservedUsage) bool {
	return serviceInActions(serviceOf(action), used.Actions)
}

func serviceInActions(svc string, actions []string) bool {
	for _, a := range actions {
		if serviceOf(a) == svc {
			return true
		}
	}

	return false
}

func wildcardHasUse(pattern string, required []string, used ObservedUsage, usedServices map[string]bool) bool {
	for _, r := range required {
		if actionMatches(pattern, r) {
			return true
		}
	}

	for _, a := range used.Actions {
		if actionMatches(pattern, a) {
			return true
		}
	}

	// Service-level data only: any use of the service counts as use.
	for svc := range usedServices {
		if actionMatches(pattern, svc+":x") || actionMatches(pattern, svc+":*") {
			return true
		}
	}

	return false
}

func escalationIn(actions []string) []string {
	if len(actions) == 0 {
		return nil
	}

	bag := Sorted{AWS: actions}
	found := findEscalation(bag).AWS
	identity := findInstanceIdentity(bag).AWS

	return Unique(append(append([]string{}, found...), identity...))
}

// Empty reports whether there is nothing to show.
func (r ObservedReport) Empty() bool {
	return len(r.Missing) == 0 && len(r.RemoveCandidates) == 0 && len(r.UnobservedWildcards) == 0 &&
		len(r.Drift) == 0 && len(r.DriftServices) == 0
}

// PrintObservedReport writes the review classes. Wording is deliberately
// "not observed" rather than "unused".
func PrintObservedReport(report ObservedReport, window time.Duration) {
	days := int(window.Hours() / 24)

	fmt.Printf("\nObserved usage over the last %d days (advice only, does not affect the result):\n", days)

	if report.Empty() {
		fmt.Println("  required, granted and observed permissions agree")

		return
	}

	printClass("Required by the IaC but not granted (deploy will fail)", report.Missing)
	printClass(fmt.Sprintf("Granted but neither required nor observed in %d days (review candidates, not proof they are unused)", days), report.RemoveCandidates)
	printClass("Wildcard grants with no observed use under them", report.UnobservedWildcards)
	printClass("Used but not explained by the IaC (drift, or something else uses this role)", report.Drift)
	printClass("Services used (service-level data only) with nothing required by the IaC", report.DriftServices)
	printClass("Of the drift above, escalation or instance-identity class: look at these first", report.Escalation)
	fmt.Println("  Rarely run jobs (disaster recovery, annual tasks) will show as review candidates.")
}

func printClass(title string, items []string) {
	if len(items) == 0 {
		return
	}

	fmt.Printf("  %s:\n", title)

	for _, i := range items {
		fmt.Printf("    %s\n", i)
	}
}

type observedFileError struct {
	file string
	err  error
}

func (e *observedFileError) Error() string {
	return fmt.Sprintf("reading observed usage file %s: %v", e.file, e.err)
}

// ReadObservedFile loads a saved usage export.
func ReadObservedFile(file string) (ObservedUsage, error) {
	var used ObservedUsage

	data, err := os.ReadFile(file) // #nosec G304 -- user-specified usage export
	if err != nil {
		return used, &observedFileError{file, err}
	}

	if err := json.Unmarshal(data, &used); err != nil {
		return used, &observedFileError{file, err}
	}

	return used, nil
}

// lastAccessedAPI is the subset of the IAM client needed for live usage data.
type lastAccessedAPI interface {
	ListEntitiesForPolicy(ctx context.Context, in *iam.ListEntitiesForPolicyInput, optFns ...func(*iam.Options)) (*iam.ListEntitiesForPolicyOutput, error)
	GenerateServiceLastAccessedDetails(ctx context.Context, in *iam.GenerateServiceLastAccessedDetailsInput, optFns ...func(*iam.Options)) (*iam.GenerateServiceLastAccessedDetailsOutput, error)
	GetServiceLastAccessedDetails(ctx context.Context, in *iam.GetServiceLastAccessedDetailsInput, optFns ...func(*iam.Options)) (*iam.GetServiceLastAccessedDetailsOutput, error)
}

// FetchObservedUsage collects last-accessed data for every role the policy is
// attached to and returns the union, keeping only use inside the window.
// Services whose actions are not tracked are returned at service level only.
func FetchObservedUsage(ctx context.Context, client lastAccessedAPI, policyArn string, window time.Duration, poll time.Duration) (ObservedUsage, []string, error) {
	used := ObservedUsage{Window: window.String()}

	entities, err := client.ListEntitiesForPolicy(ctx, &iam.ListEntitiesForPolicyInput{
		PolicyArn:    aws.String(policyArn),
		EntityFilter: types.EntityTypeRole,
	})
	if err != nil {
		return used, nil, fmt.Errorf("list entities for policy: %w", err)
	}

	var roles []string

	for _, r := range entities.PolicyRoles {
		roles = append(roles, aws.ToString(r.RoleName))
	}

	if len(roles) == 0 {
		return used, nil, fmt.Errorf("policy %s is not attached to any role, so there is no usage to observe", policyArn)
	}

	cutoff := time.Now().Add(-window)

	var actions, services []string

	for _, name := range roles {
		roleArn, err := roleARNFor(policyArn, name)
		if err != nil {
			return used, roles, err
		}

		a, s, err := roleUsage(ctx, client, roleArn, cutoff, poll)
		if err != nil {
			return used, roles, fmt.Errorf("role %s: %w", name, err)
		}

		actions = append(actions, a...)
		services = append(services, s...)
	}

	used.Actions = Unique(actions)
	used.Services = Unique(services)

	return used, roles, nil
}

// roleARNFor builds the role ARN from the policy ARN's partition and account.
// The policy may be AWS-managed (no account), in which case the role's own
// account is unknown and the caller must use --observed-file instead.
func roleARNFor(policyArn string, roleName string) (string, error) {
	parts := strings.Split(policyArn, ":")
	if len(parts) < 6 || parts[4] == "" {
		return "", fmt.Errorf("cannot derive the role ARN for %s from an AWS-managed policy ARN; use --observed-file", roleName)
	}

	return fmt.Sprintf("arn:%s:iam::%s:role/%s", parts[1], parts[4], roleName), nil
}

func roleUsage(ctx context.Context, client lastAccessedAPI, roleArn string, cutoff time.Time, poll time.Duration) ([]string, []string, error) {
	job, err := client.GenerateServiceLastAccessedDetails(ctx, &iam.GenerateServiceLastAccessedDetailsInput{
		Arn:         aws.String(roleArn),
		Granularity: types.AccessAdvisorUsageGranularityTypeActionLevel,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("generate last accessed details: %w", err)
	}

	for {
		out, err := client.GetServiceLastAccessedDetails(ctx, &iam.GetServiceLastAccessedDetailsInput{JobId: job.JobId})
		if err != nil {
			return nil, nil, fmt.Errorf("get last accessed details: %w", err)
		}

		switch out.JobStatus {
		case types.JobStatusTypeFailed:
			return nil, nil, fmt.Errorf("last accessed job failed")
		case types.JobStatusTypeCompleted:
			a, s := usageFromDetails(out.ServicesLastAccessed, cutoff)

			return a, s, nil
		}

		select {
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		case <-time.After(poll):
		}
	}
}

func usageFromDetails(services []types.ServiceLastAccessed, cutoff time.Time) ([]string, []string) {
	var actions, svcs []string

	for _, svc := range services {
		if svc.LastAuthenticated == nil || svc.LastAuthenticated.Before(cutoff) {
			continue
		}

		ns := aws.ToString(svc.ServiceNamespace)

		if len(svc.TrackedActionsLastAccessed) == 0 {
			svcs = append(svcs, ns)

			continue
		}

		for _, act := range svc.TrackedActionsLastAccessed {
			if act.LastAccessedTime != nil && !act.LastAccessedTime.Before(cutoff) {
				actions = append(actions, ns+":"+aws.ToString(act.ActionName))
			}
		}
	}

	return actions, svcs
}
