package pike_test

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	pike "github.com/jameswoolfenden/pike/src"
)

func TestGetResources(t *testing.T) {
	t.Parallel()

	type args struct {
		file    string
		dirName string
	}

	file, _ := filepath.Abs("../testdata/scan/examples/simple/aws_s3_bucket.pike.tf")
	moduleFile, _ := filepath.Abs("../testdata/modules/examples/local/module.local.tf")

	tests := []struct {
		name    string
		args    args
		want    []pike.ResourceV2
		wantErr bool
	}{
		{
			"empty",
			args{"", "../testdata/scan/examples/simple"},
			nil, true,
		},
		{
			"no_dir",
			args{file, ""},
			[]pike.ResourceV2{{
				"resource", "aws_s3_bucket", "pike", "aws", []string{"bucket"}, "", map[string][]string{"bucket": {"test"}},
			}},
			false,
		},
		{
			"dir",
			args{file, "../testdata/scan/examples/simple"},
			[]pike.ResourceV2{{
				"resource", "aws_s3_bucket", "pike", "aws", []string{"bucket"}, "", map[string][]string{"bucket": {"test"}},
			}},
			false,
		},
		{
			"module",
			args{moduleFile, "../testdata/modules/examples/local"},
			[]pike.ResourceV2{
				{
					"resource", "aws_s3_bucket", "pike", "aws", []string{"name"}, "", map[string][]string{"name": {"bucket"}},
				},
				{
					"module", "local", "", "local", []string{"source"}, "", map[string][]string{"source": {"../../"}},
				},
			},
			false,
		},
		{
			"not a path",
			args{moduleFile, "../testdata/modules/examples/rubbish"},
			[]pike.ResourceV2{
				{
					"resource", "aws_s3_bucket", "pike", "aws", []string{"name"}, "", map[string][]string{"name": {"bucket"}},
				},
				{"module", "local", "", "local", []string{"source"}, "", map[string][]string{"source": {"../../"}}},
			},
			false,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := pike.GetResources(tt.args.file, tt.args.dirName)

			if (err != nil) != tt.wantErr {
				t.Errorf("GetResources() error = %v, wantErr %v", err, tt.wantErr)

				return
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("GetResources() = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_getLocalModules(t *testing.T) {
	type args struct {
		block   *hclsyntax.Block
		dirName string
	}

	dirName, _ := filepath.Abs("../testdata/modules/examples/local")
	block := getInitialBlock(dirName + "/module.local.tf")

	duffName, _ := filepath.Abs("../testdata/modules/examples/rubbish")
	duffBlock := getInitialBlock(duffName + "/module.local.tf")

	notLocal, _ := filepath.Abs("../testdata/modules/examples/notlocal")
	notBlock := getInitialBlock(notLocal + "/module.local.tf")

	noSourceBlock := &hclsyntax.Block{
		Type:   "module",
		Labels: []string{"incomplete"},
		Body:   &hclsyntax.Body{Attributes: hclsyntax.Attributes{}},
	}

	moduleJson := make(pike.ModuleJson)
	tests := []struct {
		name    string
		args    args
		want    []pike.ResourceV2
		wantErr bool
	}{
		{
			"local",
			args{block, dirName},
			[]pike.ResourceV2{{
				"resource",
				"aws_s3_bucket",
				"pike",
				"aws",
				[]string{"name"},
				"",
				map[string][]string{"name": {"bucket"}},
			}},
			false,
		},
		{name: "rubbish", args: args{duffBlock, duffName}, wantErr: false},
		{name: "notLocal", args: args{notBlock, notLocal}, wantErr: false},
		{name: "no source attribute", args: args{noSourceBlock, dirName}, wantErr: false},
	}

	for _, tt := range tests {
		// t.Parallel()
		t.Run(tt.name, func(t *testing.T) {
			got, err := pike.GetLocalModules(tt.args.block, tt.args.dirName, moduleJson)
			if (err != nil) != tt.wantErr {
				t.Errorf("GetResources() error = %v, wantErr %v", err, tt.wantErr)

				return
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("GetLocalModules() = %v, want %v", got, tt.want)
			}
		})
	}
}

func getInitialBlock(file string) *hclsyntax.Block {
	body, _ := pike.GetResourceBlocks(file)
	if body != nil {
		blocks := body.Blocks
		block := blocks[0]

		return block
	}

	return nil
}

func TestGetModulePath(t *testing.T) {
	type args struct {
		block *hclsyntax.Block
	}

	dirName, _ := filepath.Abs("../testdata/modules/examples/local")
	block := getInitialBlock(dirName + "/module.local.tf")

	noSource := &hclsyntax.Block{
		Type:   "module",
		Labels: []string{"incomplete"},
		Body:   &hclsyntax.Body{Attributes: hclsyntax.Attributes{}},
	}

	tests := []struct {
		name string
		args args
		want string
	}{
		{"basic", args{block}, "../../"},
		{"no source attribute", args{noSource}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := pike.GetModulePath(tt.args.block); got != tt.want {
				t.Errorf("GetModulePath() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestGetBlockAttributes(t *testing.T) {
	type args struct {
		attributes []string
		block      *hclsyntax.Block
	}

	file, _ := filepath.Abs("terraform\\aws\\backup/aws_acm_certificate.tf")

	attribute := hclsyntax.Attribute{Name: "create_before_destroy"}
	attributes := hclsyntax.Attributes{
		"create_before_destroy": &attribute,
	}
	body := hclsyntax.Body{Attributes: attributes}

	closeRange := hcl.Range{
		Filename: file, Start: hcl.Pos{Line: 12, Column: 3, Byte: 245}, End: hcl.Pos{Line: 12, Column: 4, Byte: 246},
	}
	open := hcl.Range{
		Filename: file, Start: hcl.Pos{Line: 10, Column: 13, Byte: 206}, End: hcl.Pos{Line: 10, Column: 14, Byte: 207},
	}
	typeRange := hcl.Range{
		Filename: file, Start: hcl.Pos{Line: 10, Column: 3, Byte: 196}, End: hcl.Pos{Line: 10, Column: 12, Byte: 205},
	}
	block := hclsyntax.Block{
		Type: "lifecycle", Body: &body, TypeRange: typeRange, OpenBraceRange: open, CloseBraceRange: closeRange,
	}

	tests := []struct {
		name string
		args args
		want []string
	}{
		{
			"get attributes",
			args{
				[]string{"domain_name", "validation_method", "tags", "lifecycle"},
				&block,
			},
			[]string{"domain_name", "validation_method", "tags", "lifecycle", "create_before_destroy"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := pike.GetBlockAttributes(tt.args.attributes, tt.args.block); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("GetBlockAttributes() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestGetBlockAttributeValues(t *testing.T) {
	t.Parallel()

	file, err := filepath.Abs("../terraform/azurerm/backup/azurerm_private_endpoint.tf")
	if err != nil {
		t.Fatal(err)
	}

	body, err := pike.GetResourceBlocks(file)
	if err != nil {
		t.Fatal(err)
	}

	if len(body.Blocks) != 1 {
		t.Fatalf("expected 1 top-level block, got %d", len(body.Blocks))
	}

	got := pike.GetBlockAttributeValues(nil, body.Blocks[0])

	want := map[string][]string{
		"subresource_names":    {"redisCache"},
		"private_dns_zone_ids": {"/subscriptions/037ce662-dfc1-4b8b-a8a7-6c414b540ed6/resourceGroups/pike/providers/Microsoft.Network/privateDnsZones/private.beer"},
		"resource_group_name":  {"pike"},
		"location":             {"uksouth"},
		"subnet_id":            {"/subscriptions/037ce662-dfc1-4b8b-a8a7-6c414b540ed6/resourceGroups/pike/providers/Microsoft.Network/virtualNetworks/pike/subnets/pike"},
		"name":                 {"pike", "cachy", "default"},
	}
	// Attribute iteration order is map order, so compare per key with
	// order-insensitive values for the repeated "name" key.
	if len(got) != len(want) {
		t.Fatalf("GetBlockAttributeValues() = %v, want %v", got, want)
	}

	for key, values := range want {
		gotValues := append([]string(nil), got[key]...)
		wantValues := append([]string(nil), values...)

		sort.Strings(gotValues)
		sort.Strings(wantValues)

		if !reflect.DeepEqual(gotValues, wantValues) {
			t.Errorf("GetBlockAttributeValues()[%q] = %v, want %v", key, got[key], values)
		}
	}
}

func TestGetBlockAttributeValuesScalar(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	file := filepath.Join(dir, "main.tf")

	src := `resource "aws_pricingplanmanager_subscription" "pike" {
  plan_family   = "CloudFront"
  approval_mode = "IMMEDIATE"
  usage_level   = var.level
  label         = "pre-${var.x}"
  enabled       = true
}
`
	if err := os.WriteFile(file, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}

	body, err := pike.GetResourceBlocks(file)
	if err != nil {
		t.Fatal(err)
	}

	got := pike.GetBlockAttributeValues(nil, body.Blocks[0])

	want := map[string][]string{
		"plan_family":   {"CloudFront"},
		"approval_mode": {"IMMEDIATE"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("GetBlockAttributeValues() = %v, want %v", got, want)
	}
}

func TestGetPermission(t *testing.T) {
	t.Parallel()

	type args struct {
		result pike.ResourceV2
	}

	tests := []struct {
		name    string
		args    args
		want    pike.Sorted
		wantErr bool
	}{
		{
			name: "parse",
			args: args{
				result: pike.ResourceV2{
					TypeName:     "resource",
					Name:         "aws_acm_certificate",
					ResourceName: "pike",
					Provider:     "aws",
					Attributes: []string{
						"domain_name",
						"validation_method",
						"tags",
						"lifecycle",
						"create_before_destroy",
					},
				},
			},
			want: pike.Sorted{
				AWS: []string{
					"acm:AddTagsToCertificate",
					"acm:RemoveTagsFromCertificate",
					"acm:RequestCertificate",
					"acm:DescribeCertificate",
					"acm:ListTagsForCertificate",
					"acm:DeleteCertificate",
					"acm:DeleteCertificate",
				},
				PlanAWS: nil,
			},
		},
		{
			name: "no tags",
			args: args{
				result: pike.ResourceV2{
					TypeName:     "resource",
					Name:         "aws_acm_certificate",
					ResourceName: "pike",
					Provider:     "aws",
					Attributes: []string{
						"domain_name",
						"validation_method",
						"lifecycle",
						"create_before_destroy",
					},
				},
			},
			want: pike.Sorted{AWS: []string{
				"acm:RequestCertificate",
				"acm:DescribeCertificate",
				"acm:ListTagsForCertificate",
				"acm:DeleteCertificate",
				"acm:DeleteCertificate",
			}},
		},
		{
			name: "no-provider",
			args: args{
				result: pike.ResourceV2{
					TypeName:     "resource",
					Name:         "bogus_test",
					ResourceName: "pike",
					Provider:     "bogus",
					Attributes: []string{
						"domain_name",
						"validation_method",
						"tags",
						"lifecycle",
						"create_before_destroy",
					},
				},
			},
			want: pike.Sorted{},
		},
		{
			name: "no-iam",
			args: args{
				result: pike.ResourceV2{
					TypeName:     "resource",
					Name:         "random_string",
					ResourceName: "pike",
					Provider:     "random",
					Attributes: []string{
						"length",
						"special",
					},
				},
			},
			want: pike.Sorted{},
		},
		{name: "not-implemented", args: args{result: pike.ResourceV2{Provider: "linode"}}},
		{name: "bogus", args: args{result: pike.ResourceV2{Provider: "bogus"}}},
		{
			name: "azure",
			args: args{
				result: pike.ResourceV2{
					TypeName:     "resource",
					Name:         "azurerm_key_vault",
					ResourceName: "MyDemoApiKey",
					Provider:     "azurerm",
					Attributes:   []string{"name", "name", "resource_group"},
				},
			},
			want: pike.Sorted{
				AZURE: []string{
					"Microsoft.Resources/subscriptions/resourcegroups/read",
					"Microsoft.KeyVault/vaults/read",
					"Microsoft.KeyVault/vaults/write",
					"Microsoft.KeyVault/vaults/read",
					"Microsoft.Resources/subscriptions/resourcegroups/read",
					"Microsoft.KeyVault/vaults/write",
					"Microsoft.KeyVault/locations/deletedVaults/read",
					"Microsoft.KeyVault/vaults/delete",
				},
				PlanAZURE: []string{
					"Microsoft.KeyVault/vaults/read",
					"Microsoft.Resources/subscriptions/resourcegroups/read",
				},
			},
		},
		{
			name: "google",
			args: args{
				result: pike.ResourceV2{
					TypeName: "resource", Name: "google_compute_instance", ResourceName: "found", Provider: "google",
					Attributes: []string{"name", "machine_type", "zone"},
				},
			},
			want: pike.Sorted{
				GCP: []string{
					"compute.zones.get",
					"compute.instances.create",
					"compute.instances.get",
					"compute.disks.create",
					"compute.disks.create",
					"compute.subnetworks.use",
					"compute.subnetworks.useExternalIp",
					"compute.instances.setMetadata",
					"compute.instances.delete",
					"compute.instances.setLabels",
					"compute.disks.setLabels",
					"compute.instances.updateNetworkInterface",
					"compute.instances.get",
					"compute.zones.get",
					"compute.instances.delete",
				},
				PlanGCP: []string{
					"compute.instances.get",
					"compute.zones.get",
				},
			},
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := pike.GetPermission(tt.args.result)

			if (err != nil) != tt.wantErr {
				t.Errorf("GetPermission() error = %v, wantErr %v", err, tt.wantErr)

				return
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("GetPermission() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestGetResourceBlocks(t *testing.T) {
	t.Parallel()

	type args struct {
		file string
	}

	empty := hcl.Range{
		Filename: "testdata/scan/examples/empty/empty.tf",
		Start:    hcl.Pos{Line: 1, Column: 1},
		End:      hcl.Pos{Line: 1, Column: 1},
	}

	random := hcl.Range{
		Filename: "testdata/scan/examples/random/random_string.pike.tf",
		Start:    hcl.Pos{Line: 1, Column: 1},
		End:      hcl.Pos{Line: 6, Column: 1, Byte: 119},
	}
	tests := []struct {
		name    string
		args    args
		want    hcl.Range
		wantErr bool
	}{
		{
			name: "pass",
			args: args{"testdata/scan/examples/random/random_string.pike.tf"},
			want: random,
		},
		{
			name: "empty",
			args: args{"testdata/scan/examples/empty/empty.tf"},
			want: empty,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := pike.GetResourceBlocks(tt.args.file)

			if (err != nil) != tt.wantErr {
				t.Errorf("GetResourceBlocks() error = %v, wantErr %v", err, tt.wantErr)

				return
			}

			if !reflect.DeepEqual(got.SrcRange, tt.want) {
				t.Errorf("GetResourceBlocks() = %v, want %v", got.SrcRange, tt.want)
			}
		})
	}
}

func TestExtractIAMBindings(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		body *hclsyntax.Body
		want []pike.IAMBinding
	}{
		{
			name: "nil body",
			body: nil,
			want: nil,
		},
		{
			name: "empty body",
			body: &hclsyntax.Body{},
			want: nil,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := pike.ExtractIAMBindings(tt.body)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ExtractIAMBindings() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestGetModuleJson(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		dir     string
		wantErr bool
		wantNil bool
	}{
		{
			name:    "non-existent directory returns empty map",
			dir:     "/tmp/nonexistent-dir-pike-test-12345",
			wantErr: false,
			wantNil: false,
		},
		{
			name:    "empty string returns empty map",
			dir:     "",
			wantErr: false,
			wantNil: false,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := pike.GetModuleJson(tt.dir)
			if (err != nil) != tt.wantErr {
				t.Errorf("GetModuleJson() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr && !tt.wantNil && got == nil {
				t.Errorf("GetModuleJson() returned nil map, want non-nil")
			}
		})
	}
}

func TestDetectBackend(t *testing.T) {
	t.Parallel()

	type args struct {
		resource  pike.ResourceV2
		block     *hclsyntax.Block
		resources []pike.ResourceV2
	}

	resource := pike.ResourceV2{
		TypeName:     "terraform",
		Name:         "",
		ResourceName: "",
		Provider:     "",
		Attributes:   nil,
	}

	convert := pike.ResourceV2{
		TypeName:     "terraform",
		Name:         "backend",
		ResourceName: "",
		Provider:     "aws",
		Attributes:   []string{"s3"},
	}

	var wanted []pike.ResourceV2

	want := pike.ResourceV2{
		TypeName:     "terraform",
		Name:         "backend",
		ResourceName: "string",
		Provider:     "aws",
		Attributes:   []string{"s3"},
	}
	wanted = append(wanted, want)
	wanted = append(wanted, convert)

	ablock := hclsyntax.Block{
		Type:   "backend",
		Labels: []string{"s3"},
		Body:   nil,
	}

	blocks := hclsyntax.Blocks{
		&ablock,
	}

	test := hclsyntax.Body{
		Attributes: nil,
		Blocks:     blocks,
		SrcRange:   hcl.Range{},
		EndRange:   hcl.Range{},
	}

	block := hclsyntax.Block{
		Type: "terraform",
		Body: &test,
	}

	emptyBlock := hclsyntax.Block{}
	item := pike.ResourceV2{
		TypeName:     "terraform",
		Name:         "backend",
		ResourceName: "string",
		Provider:     "aws",
		Attributes:   []string{"s3"},
	}

	var empty []pike.ResourceV2

	var found []pike.ResourceV2

	var nought []pike.ResourceV2

	found = append(found, item)

	tests := []struct {
		name string
		args args
		want []pike.ResourceV2
	}{
		{name: "nothing", args: args{resource, &emptyBlock, empty}, want: nought},
		{name: "backend", args: args{resource, &block, found}, want: wanted},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := pike.DetectBackend(tt.args.resource, tt.args.block, tt.args.resources)

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("DetectBackend() got = %v, want %v", got, tt.want)
			}
		})
	}
}
