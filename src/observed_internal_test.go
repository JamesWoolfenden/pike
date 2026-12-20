package pike

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	"github.com/aws/aws-sdk-go-v2/service/iam/types"
	"github.com/stretchr/testify/assert"
)

func TestParseObservedWindow(t *testing.T) {
	t.Parallel()

	for in, want := range map[string]time.Duration{
		"":    DefaultObservedWindow,
		"30d": 30 * 24 * time.Hour,
		"2w":  14 * 24 * time.Hour,
		"36h": 36 * time.Hour,
	} {
		got, err := ParseObservedWindow(in)
		assert.NoError(t, err, in)
		assert.Equal(t, want, got, in)
	}

	for _, bad := range []string{"x", "0d", "-1d", "d"} {
		_, err := ParseObservedWindow(bad)
		assert.Error(t, err, bad)
	}
}

func TestGrantedActions(t *testing.T) {
	t.Parallel()

	got, err := grantedActions(`{"Statement":[
		{"Effect":"Allow","Action":["s3:GetObject","s3:PutObject"]},
		{"Effect":"Allow","Action":"sqs:*"},
		{"Effect":"Deny","Action":"iam:*"}]}`)
	assert.NoError(t, err)
	assert.Equal(t, []string{"s3:GetObject", "s3:PutObject", "sqs:*"}, got)

	got, err = grantedActions(`{"Statement":{"Effect":"Allow","Action":"ec2:Describe*"}}`)
	assert.NoError(t, err)
	assert.Equal(t, []string{"ec2:Describe*"}, got)

	_, err = grantedActions(`not json`)
	assert.Error(t, err)
}

func TestClassifyObserved(t *testing.T) {
	t.Parallel()

	required := []string{"s3:GetObject", "s3:PutObject", "kms:Decrypt"}
	granted := []string{"s3:GetObject", "s3:PutObject", "s3:DeleteObject", "sqs:*", "lambda:InvokeFunction"}
	used := ObservedUsage{
		Actions:  []string{"s3:GetObject", "s3:ListBucket", "iam:PassRole"},
		Services: []string{"lambda"},
	}

	r := ClassifyObserved(required, granted, used)

	assert.Equal(t, []string{"kms:Decrypt"}, r.Missing)
	// s3:DeleteObject: s3 has action-level data and it was not seen.
	// lambda:InvokeFunction: lambda only has service-level data, so not a candidate.
	assert.Equal(t, []string{"s3:DeleteObject"}, r.RemoveCandidates)
	assert.Equal(t, []string{"sqs:*"}, r.UnobservedWildcards)
	assert.Equal(t, []string{"iam:PassRole", "s3:ListBucket"}, r.Drift)
	assert.Equal(t, []string{"lambda"}, r.DriftServices)
	assert.Contains(t, r.Escalation, "iam:PassRole")
	assert.False(t, r.Empty())
}

func TestClassifyObserved_Agreement(t *testing.T) {
	t.Parallel()

	r := ClassifyObserved([]string{"s3:GetObject"}, []string{"s3:GetObject"}, ObservedUsage{Actions: []string{"s3:GetObject"}})
	assert.True(t, r.Empty())
}

func TestReadObservedFile(t *testing.T) {
	t.Parallel()

	f := filepath.Join(t.TempDir(), "usage.json")
	assert.NoError(t, os.WriteFile(f, []byte(`{"actions":["s3:GetObject"],"services":["sqs"]}`), 0o600))

	got, err := ReadObservedFile(f)
	assert.NoError(t, err)
	assert.Equal(t, []string{"s3:GetObject"}, got.Actions)
	assert.Equal(t, []string{"sqs"}, got.Services)

	_, err = ReadObservedFile(filepath.Join(t.TempDir(), "missing.json"))
	assert.Error(t, err)
}

type fakeLastAccessed struct {
	polls int
}

func (f *fakeLastAccessed) ListEntitiesForPolicy(context.Context, *iam.ListEntitiesForPolicyInput, ...func(*iam.Options)) (*iam.ListEntitiesForPolicyOutput, error) {
	return &iam.ListEntitiesForPolicyOutput{PolicyRoles: []types.PolicyRole{{RoleName: aws.String("deployer")}}}, nil
}

func (f *fakeLastAccessed) GenerateServiceLastAccessedDetails(_ context.Context, in *iam.GenerateServiceLastAccessedDetailsInput, _ ...func(*iam.Options)) (*iam.GenerateServiceLastAccessedDetailsOutput, error) {
	if aws.ToString(in.Arn) != "arn:aws:iam::123456789012:role/deployer" || in.Granularity != types.AccessAdvisorUsageGranularityTypeActionLevel {
		return nil, assert.AnError
	}

	return &iam.GenerateServiceLastAccessedDetailsOutput{JobId: aws.String("job")}, nil
}

func (f *fakeLastAccessed) GetServiceLastAccessedDetails(context.Context, *iam.GetServiceLastAccessedDetailsInput, ...func(*iam.Options)) (*iam.GetServiceLastAccessedDetailsOutput, error) {
	f.polls++
	if f.polls < 2 {
		return &iam.GetServiceLastAccessedDetailsOutput{JobStatus: types.JobStatusTypeInProgress}, nil
	}

	recent := aws.Time(time.Now().Add(-24 * time.Hour))
	old := aws.Time(time.Now().Add(-90 * 24 * time.Hour))

	return &iam.GetServiceLastAccessedDetailsOutput{
		JobStatus: types.JobStatusTypeCompleted,
		ServicesLastAccessed: []types.ServiceLastAccessed{
			{ServiceNamespace: aws.String("s3"), LastAuthenticated: recent, TrackedActionsLastAccessed: []types.TrackedActionLastAccessed{
				{ActionName: aws.String("GetObject"), LastAccessedTime: recent},
				{ActionName: aws.String("DeleteObject"), LastAccessedTime: old},
			}},
			{ServiceNamespace: aws.String("sqs"), LastAuthenticated: recent},
			{ServiceNamespace: aws.String("sns"), LastAuthenticated: old},
		},
	}, nil
}

func TestFetchObservedUsage(t *testing.T) {
	t.Parallel()

	used, roles, err := FetchObservedUsage(context.Background(), &fakeLastAccessed{},
		"arn:aws:iam::123456789012:policy/deploy", DefaultObservedWindow, time.Millisecond)
	assert.NoError(t, err)
	assert.Equal(t, []string{"deployer"}, roles)
	assert.Equal(t, []string{"s3:GetObject"}, used.Actions)
	assert.Equal(t, []string{"sqs"}, used.Services)
}

func TestFetchObservedUsage_AWSManagedPolicy(t *testing.T) {
	t.Parallel()

	_, _, err := FetchObservedUsage(context.Background(), &fakeLastAccessed{},
		"arn:aws:iam::aws:policy/ReadOnlyAccess", DefaultObservedWindow, time.Millisecond)
	assert.Error(t, err)
}

func TestCompareAWSRoleObserved_FileIsAdviceOnly(t *testing.T) {
	t.Parallel()

	const directory = "testdata/compare/aws_simple"

	dir := t.TempDir()
	baseline := filepath.Join(dir, "baseline.json")
	usage := filepath.Join(dir, "usage.json")
	assert.NoError(t, os.WriteFile(usage, []byte(`{"actions":["sts:AssumeRole"]}`), 0o600))

	same, err := compareAWSRoleObserved(directory, "arn:aws:iam::123456789012:policy/x", false, false, baseline, baseline,
		ObservedOptions{File: usage})
	assert.NoError(t, err)
	assert.True(t, same, "observed usage must not change the compare result")

	_, err = compareAWSRoleObserved(directory, "arn:aws:iam::123456789012:policy/x", false, false, baseline, "",
		ObservedOptions{File: filepath.Join(dir, "missing.json")})
	assert.Error(t, err)
}
