package main

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"time"

	"github.com/jameswoolfenden/pike/internal/parse"
	pike "github.com/jameswoolfenden/pike/src"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/urfave/cli/v2"
)

func main() {
	var (
		branch             string
		directory          string
		destination        string
		file               string
		output             string
		arn                string
		wait               int
		init               bool
		autoAppend         bool
		write              bool
		enableResources    bool
		suppressDeprecated bool
		strict             bool
		legacy             bool
		sensitive          bool
		repository         string
		region             string
		workflow           string
		name               string
		provider           string
		outfile            string
		policyName         string
		targetFile         string
		writeBaseline      string
		observed           bool
		observedFile       string
		observedWindow     string
		noLint             bool
	)

	log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr})
	app := &cli.App{
		EnableBashCompletion: true,
		Flags:                []cli.Flag{},
		UsageText:            "Pike is a CLI for investigating IAM permissions",
		Commands: []*cli.Command{
			{
				Name:    "make",
				Aliases: []string{"m"},
				Usage:   "make the policy/role required for this IAC to deploy",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:        "directory",
						Aliases:     []string{"d"},
						Usage:       "Directory to scan (defaults to .)",
						Value:       ".",
						Destination: &directory,
					},
					&cli.StringFlag{
						Name:        "provider",
						Aliases:     []string{"p"},
						Usage:       "Cloud provider: aws (default), gcp, azure",
						Destination: &provider,
					},
				},
				Action: func(*cli.Context) error {
					switch provider {
					case "gcp", "google":
						id, err := pike.MakeGCP(directory)
						if err != nil {
							return fmt.Errorf("make gcp failed: %w", err)
						}
						if id != nil {
							fmt.Print(*id)
						}
					case "azure", "azurerm":
						id, err := pike.MakeAzure(directory)
						if err != nil {
							return fmt.Errorf("make azure failed: %w", err)
						}
						if id != nil {
							fmt.Print(*id)
						}
					default:
						arn, err := pike.Make(directory)
						if err != nil {
							return fmt.Errorf("make failed: %w", err)
						}
						if arn != nil {
							fmt.Print(*arn)
						}
					}
					return nil
				},
			},
			{
				Name:    "apply",
				Aliases: []string{"a"},
				Usage:   "Create a policy and use it to instantiate the IAC",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:        "directory",
						Aliases:     []string{"d"},
						Usage:       "Directory to scan (defaults to .)",
						Value:       ".",
						Destination: &directory,
					},
					&cli.StringFlag{
						Name:        "region",
						Aliases:     []string{"g"},
						Usage:       "The region",
						DefaultText: "eu-west-2",
						Destination: &region,
					},
				},
				Action: func(*cli.Context) error {
					return pike.Apply(directory, region)
				},
			},
			{
				Name:    "remote",
				Aliases: []string{"o"},
				Usage:   "Create/Update the Policy and set credentials/secret for Github Action",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:        "directory",
						Aliases:     []string{"d"},
						Usage:       "Directory to scan (defaults to .)",
						Value:       ".",
						Destination: &directory,
					},
					&cli.StringFlag{
						Name:        "repository",
						Aliases:     []string{"r"},
						Usage:       "The github repository and owner (to set secrets) e.g. jameswoolfenden/terraform-aws-s3",
						Destination: &repository,
						Required:    true,
					},
					&cli.StringFlag{
						Name:        "region",
						Aliases:     []string{"g"},
						Usage:       "The region",
						DefaultText: "eu-west-2",
						Destination: &region,
					},
				},
				Action: func(*cli.Context) error {
					return pike.Remote(directory, repository, region)
				},
			},
			{
				Name:    "scan",
				Aliases: []string{"s"},
				Usage:   "scan a directory for IAM code",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:        "directory",
						Aliases:     []string{"d"},
						Usage:       "Directory to scan (defaults to .)",
						Value:       ".",
						Destination: &directory,
					},
					&cli.StringFlag{
						Name:        "output",
						Aliases:     []string{"o"},
						Usage:       "Output types e.g. `json` terraform",
						Value:       "terraform",
						Destination: &output,
						EnvVars:     []string{"OUTPUT"},
					},
					&cli.StringFlag{
						Name:        "file",
						Aliases:     []string{"f"},
						Usage:       "File to scan",
						Destination: &file,
					},
					&cli.BoolFlag{
						Name:        "init",
						Aliases:     []string{"i"},
						Usage:       "Run Terraform init to download modules",
						Destination: &init,
					},
					&cli.BoolFlag{
						Name:        "write",
						Aliases:     []string{"w"},
						Usage:       "Write the policy output to a file at .pike",
						Destination: &write,
					},
					&cli.BoolFlag{
						Name:        "enableResources",
						Aliases:     []string{"e"},
						Usage:       "Add resource constraints to policy (AWS only)",
						Destination: &enableResources,
					},
					&cli.StringFlag{
						Name:        "provider",
						Aliases:     []string{"p"},
						Usage:       "Filter results for just this provider (e.g. aws, gcp, azure)",
						Destination: &provider,
					},
					&cli.StringFlag{
						Name:        "outfile",
						Usage:       "filepath you want to write to the policy to",
						Destination: &outfile,
					},
					&cli.StringFlag{
						Name:        "policyName",
						Usage:       "the name of the policy you want to write",
						Destination: &policyName,
					},
					&cli.BoolFlag{
						Name:        "suppress-deprecated",
						Aliases:     []string{"suppress"},
						Usage:       "Suppress deprecation warnings for resources",
						Destination: &suppressDeprecated,
					},
					&cli.BoolFlag{
						Name:        "legacy",
						Usage:       "Use legacy single-role output instead of the default two-role (plan + apply) output",
						Destination: &legacy,
					},
					&cli.BoolFlag{
						Name:        "strict",
						Usage:       "Exit non-zero when escalation-class permissions are present",
						Destination: &strict,
					},
					&cli.BoolFlag{
						Name:        "no-lint",
						Usage:       "Suppress the escalation-class warning — for callers piping policy output",
						Destination: &noLint,
					},
					&cli.BoolFlag{
						Name:        "sensitive",
						Usage:       "Output three-role split: safe (no high-risk deletes), delete (break-glass), plan (read-only)",
						Destination: &sensitive,
					},
				},
				Action: func(c *cli.Context) error {
					// Support positional argument for directory
					if c.Args().Len() > 0 {
						directory = c.Args().First()
					}
					if file == "" {
						return pike.Scan(directory, output, nil, init, write, enableResources, provider, outfile, policyName, suppressDeprecated, legacy, strict, noLint, sensitive)
					}

					return pike.Scan(directory, output, &file, init, write, enableResources, provider, outfile, policyName, suppressDeprecated, legacy, strict, noLint, sensitive)
				},
			},
			{
				Name:    "audit",
				Aliases: []string{"au"},
				Usage:   "audit IAM resources defined in Terraform for over-broad or escalation-prone grants",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:        "directory",
						Aliases:     []string{"d"},
						Usage:       "Directory to scan (defaults to .)",
						Value:       ".",
						Destination: &directory,
					},
					&cli.StringFlag{
						Name:        "output",
						Aliases:     []string{"o"},
						Usage:       "Output format: text or json",
						Value:       "text",
						Destination: &output,
					},
					&cli.StringFlag{
						Name:  "min-severity",
						Usage: "Minimum severity to report: info|low|medium|high|critical",
						Value: "low",
					},
				},
				Action: func(c *cli.Context) error {
					return pike.Audit(directory, output, pike.ParseSeverity(c.String("min-severity")))
				},
			},
			{
				Name:    "runtime",
				Aliases: []string{"rt"},
				Usage:   "detect runtime IAM permissions needed by service accounts",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:        "directory",
						Aliases:     []string{"d"},
						Usage:       "Directory to scan (defaults to .)",
						Value:       ".",
						Destination: &directory,
					},
					&cli.StringFlag{
						Name:        "output",
						Aliases:     []string{"o"},
						Usage:       "Output types e.g. `json` terraform",
						Value:       "terraform",
						Destination: &output,
						EnvVars:     []string{"OUTPUT"},
					},
					&cli.StringFlag{
						Name:        "file",
						Aliases:     []string{"f"},
						Usage:       "File to scan",
						Destination: &file,
					},
					&cli.BoolFlag{
						Name:        "init",
						Aliases:     []string{"i"},
						Usage:       "Run Terraform init to download modules",
						Destination: &init,
					},
					&cli.StringFlag{
						Name:        "provider",
						Aliases:     []string{"p"},
						Usage:       "Filter results for just this provider (e.g. aws, gcp, azure)",
						Destination: &provider,
					},
				},
				Action: func(*cli.Context) error {
					if file == "" {
						return pike.Runtime(directory, output, nil, init, provider)
					}

					return pike.Runtime(directory, output, &file, init, provider)
				},
			},
			{
				Name:    "compare",
				Aliases: []string{"c"},
				Usage:   "policy comparison of deployed versus IAC",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:        "directory",
						Aliases:     []string{"d"},
						Usage:       "Directory to scan (defaults to .)",
						Value:       ".",
						Destination: &directory,
					},
					&cli.StringFlag{
						Name:        "arn",
						Aliases:     []string{"a"},
						Usage:       "Policy identifier e.g. arn, gcp role path",
						Required:    true,
						Destination: &arn,
						EnvVars:     []string{"ARN"},
					},
					&cli.BoolFlag{
						Name:        "init",
						Aliases:     []string{"i"},
						Usage:       "Run Terraform init to download modules",
						Destination: &init,
					},
					&cli.BoolFlag{
						Name:        "strict",
						Usage:       "Exit non-zero when escalation-class permissions are present, even if policies match",
						Destination: &strict,
					},
					&cli.StringFlag{
						Name:        "target-file",
						Aliases:     []string{"t"},
						Usage:       "Read the baseline policy from this local file instead of calling the live AWS/GCP API — no cloud credentials needed",
						Destination: &targetFile,
					},
					&cli.StringFlag{
						Name:        "write-baseline",
						Usage:       "Write the freshly generated IaC policy to this path, to seed or refresh a --target-file baseline",
						Destination: &writeBaseline,
					},
					&cli.BoolFlag{
						Name:        "observed",
						Usage:       "AWS only: also report what the role(s) actually used (IAM last-accessed data) as review advice; never changes the result",
						Destination: &observed,
					},
					&cli.StringFlag{
						Name:        "observed-window",
						Usage:       "How far back usage counts as observed, e.g. 30d, 8w",
						Value:       "30d",
						Destination: &observedWindow,
					},
					&cli.StringFlag{
						Name:        "observed-file",
						Usage:       "Read observed usage from this JSON export instead of calling AWS",
						Destination: &observedFile,
					},
				},
				Action: func(*cli.Context) error {
					window, err := pike.ParseObservedWindow(observedWindow)
					if err != nil {
						return err
					}

					theSame, err := pike.CompareObserved(directory, arn, init, strict, targetFile, writeBaseline,
						pike.ObservedOptions{Live: observed, File: observedFile, Window: window})
					if err != nil {
						return err
					}

					if !theSame {
						return cli.Exit("policies differ", 1)
					}

					return nil
				},
			},
			{
				Name:    "inspect",
				Aliases: []string{"x"},
				Usage:   "policy comparison of environment versus IAC",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:        "directory",
						Aliases:     []string{"d"},
						Usage:       "Directory to scan (defaults to .)",
						Value:       ".",
						Destination: &directory,
					},
					&cli.BoolFlag{
						Name:        "init",
						Aliases:     []string{"i"},
						Usage:       "Run Terraform init to download modules",
						Destination: &init,
					},
				},
				Action: func(*cli.Context) error {
					Difference, err := pike.Inspect(directory, init)
					if err != nil {
						return err
					}
					if Difference.Under != nil {

						fmt.Println("The following are under-permissive: ")

						for _, v := range Difference.Under {
							fmt.Println(v)
						}

						return errors.New("under-permissive")
					}

					if Difference.Over != nil {

						fmt.Println("The following are over-permissive: ")

						for _, v := range Difference.Over {
							fmt.Println(v)
						}
						return errors.New("over-permissive")
					}

					return nil
				},
			},
			{
				Name:    "watch",
				Aliases: []string{"w"},
				Usage:   "Waits for policy update",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:        "arn",
						Aliases:     []string{"a"},
						Usage:       "Policy identifier (ARN) of the policy to watch",
						Required:    true,
						Destination: &arn,
						EnvVars:     []string{"ARN"},
					},
					&cli.IntFlag{
						Name:        "wait",
						Aliases:     []string{"W"},
						Value:       100,
						Usage:       "Time to wait for policy change (in tenths of seconds)",
						Destination: &wait,
						EnvVars:     []string{"WAIT"},
					},
				},
				Action: func(*cli.Context) error {
					return pike.Watch(arn, wait)
				},
			},
			{
				Name:    "readme",
				Aliases: []string{"r"},
				Usage:   "Looks in dir for a README.md and updates it with the Policy required to build the code",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:        "directory",
						Aliases:     []string{"d"},
						Usage:       "Directory to scan (defaults to .)",
						Value:       ".",
						Destination: &directory,
					},
					&cli.StringFlag{
						Name:        "output",
						Aliases:     []string{"o"},
						Usage:       "Output types e.g. `json` terraform",
						Value:       "terraform",
						Destination: &output,
						EnvVars:     []string{"OUTPUT"},
					},
					&cli.BoolFlag{
						Name:        "init",
						Aliases:     []string{"i"},
						Usage:       "Run Terraform init to download modules",
						Destination: &init,
					},
					&cli.BoolFlag{
						Name:        "auto-append",
						Aliases:     []string{"A"},
						Usage:       "Automatically adds policy section to the end of Readme",
						Destination: &autoAppend,
					},
					&cli.BoolFlag{
						Name:        "legacy",
						Usage:       "Use legacy single-role output instead of the default two-role (plan + apply) output",
						Destination: &legacy,
					},
				},
				Action: func(*cli.Context) error {
					return pike.Readme(directory, output, init, autoAppend, legacy)
				},
			},
			{
				Name:    "invoke",
				Aliases: []string{"i"},
				Usage:   "Triggers a gitHub action specified with the workflow flag",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:        "repository",
						Aliases:     []string{"r"},
						Usage:       "The github repository and owner (to set secrets) e.g. jameswoolfenden/pike   ",
						Destination: &repository,
					},
					&cli.StringFlag{
						Name:        "workflow",
						Usage:       "Github action workflows filename",
						Value:       "main.yml",
						Destination: &workflow,
					},
					&cli.StringFlag{
						Name:        "branch",
						Aliases:     []string{"b"},
						Value:       "main",
						Destination: &branch,
						Usage:       "The branch to use when invoke is called",
					},
				},
				Action: func(*cli.Context) error {
					return pike.InvokeGithubDispatchEvent(repository, workflow, branch)
				},
			},
			{
				Name:    "parse",
				Aliases: []string{"p"},
				Usage:   "Extract provider resources and datasources from Terraform schema (authoritative method), triggers a gitHub action specified with the workflow flag",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:        "directory",
						Aliases:     []string{"d"},
						Usage:       "Directory to scan (optional, only used as fallback if schema extraction fails)",
						Value:       ".",
						Destination: &directory,
					},
					&cli.StringFlag{
						Name:        "name",
						Aliases:     []string{"n"},
						Usage:       "The name of the provider (google, aws, or azurerm)",
						Required:    true,
						Destination: &name,
					},
				},
				Action: func(*cli.Context) error {
					return parse.Parse(directory, name)
				},
			},
			{
				Name:    "deprecated",
				Aliases: []string{"dep"},
				Usage:   "List resources and datasources flagged as deprecated by the latest provider schema",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:        "name",
						Aliases:     []string{"n"},
						Usage:       "Limit to one provider (aws, azurerm, google). Empty = all.",
						Value:       "",
						Destination: &name,
					},
					&cli.StringFlag{
						Name:        "output",
						Aliases:     []string{"o"},
						Usage:       "Output format: text (default) or json",
						Value:       "text",
						Destination: &output,
					},
				},
				Action: func(*cli.Context) error {
					rendered, err := pike.FormatDeprecated(pike.Deprecated(name), output)
					if err != nil {
						return fmt.Errorf("format deprecated: %w", err)
					}
					fmt.Print(rendered)
					return nil
				},
			},
			{
				Name:    "pull",
				Aliases: []string{"l"},
				Usage:   "Clones remote repo and scans it using pike",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:        "directory",
						Aliases:     []string{"d"},
						Usage:       "Directory to scan (defaults to .)",
						Value:       ".",
						Destination: &directory,
					},
					&cli.StringFlag{
						Name:        "destination",
						Aliases:     []string{"dest"},
						Usage:       "Where to clone repository",
						Value:       ".destination",
						Destination: &destination,
					},

					&cli.StringFlag{
						Name:        "output",
						Aliases:     []string{"o"},
						Usage:       "Policy Output types e.g. `json` terraform",
						Value:       "terraform",
						Destination: &output,
						EnvVars:     []string{"OUTPUT"},
					},
					&cli.StringFlag{
						Name:        "repository",
						Aliases:     []string{"r"},
						Usage:       "Repository url",
						Required:    true,
						Destination: &repository,
					},
					&cli.BoolFlag{
						Name:        "init",
						Aliases:     []string{"i"},
						Usage:       "Run Terraform init to download modules",
						Destination: &init,
					},
					&cli.BoolFlag{
						Name:        "write",
						Aliases:     []string{"w"},
						Usage:       "Write the policy output to a file at .pike",
						Destination: &write,
					},
					&cli.BoolFlag{
						Name:        "enableResources",
						Aliases:     []string{"e"},
						Usage:       "Add resource constraints to policy (AWS only)",
						Destination: &enableResources,
					},
				},
				Action: func(*cli.Context) error {
					return pike.Repository(repository, destination, directory, output, init, write, enableResources)
				},
			},
			{
				Name:      "version",
				Aliases:   []string{"v"},
				Usage:     "Outputs the application version",
				UsageText: "pike version",
				Action: func(*cli.Context) error {
					fmt.Println(pike.Version)

					return nil
				},
			},
		},
		Name:     "pike",
		Usage:    "Generate IAM policy from your IAC code",
		Compiled: time.Time{},
		Authors:  []*cli.Author{{Name: "James Woolfenden", Email: "james.woolfenden@gmail.com"}},
		Version:  pike.Version,
	}
	sort.Sort(cli.FlagsByName(app.Flags))
	sort.Sort(cli.CommandsByName(app.Commands))

	if err := app.Run(os.Args); err != nil {
		// urfave/cli handles cli.ExitCoder internally (prints + exits with
		// the coded status). Anything else is logged with the error attached
		// and we exit 1. Note: zerolog events need a terminating .Msg/.Send
		// to actually emit - a bare log.Fatal().Err(err) is a no-op.
		log.Error().Err(err).Msg("command failed")
		os.Exit(1)
	}
}
