package pike

import "testing"

// These IAM actions are well-established privilege-escalation primitives
// (Rhino Security Labs' catalog) that escalationAWS previously omitted,
// letting IaC granting exactly one of them slip past pike scan's warning,
// `pike compare --strict`, `pike audit`, and `pike scan --output split`.
func TestEscalationAWS_IncludesKnownPrivescActions(t *testing.T) {
	t.Parallel()

	want := []string{
		"iam:AttachUserPolicy",
		"iam:AttachGroupPolicy",
		"iam:PutUserPolicy",
		"iam:PutGroupPolicy",
		"iam:AddUserToGroup",
		"iam:CreateLoginProfile",
		"iam:UpdateLoginProfile",
	}
	for _, action := range want {
		if !escalationAWS[action] {
			t.Errorf("escalationAWS missing known privesc action %q", action)
		}
	}
}

func TestFindEscalation_DetectsNewAWSActions(t *testing.T) {
	t.Parallel()

	found := findEscalation(Sorted{AWS: []string{"iam:AttachUserPolicy", "s3:GetObject"}})
	if len(found.AWS) != 1 || found.AWS[0] != "iam:AttachUserPolicy" {
		t.Errorf("got %v, want [iam:AttachUserPolicy]", found.AWS)
	}
}

func TestFindEscalationCombos(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		bag  Sorted
		want int
	}{
		{
			"PassRole alone is not a combo",
			Sorted{AWS: []string{"iam:PassRole", "s3:GetObject"}},
			0,
		},
		{
			"PassRole + lambda:CreateFunction is a combo",
			Sorted{AWS: []string{"iam:PassRole", "lambda:CreateFunction"}},
			1,
		},
		{
			"PassRole + ec2:RunInstances is a combo",
			Sorted{AWS: []string{"iam:PassRole", "ec2:RunInstances"}},
			1,
		},
		{
			"CreateAccessKey + ListUsers is a combo",
			Sorted{AWS: []string{"iam:CreateAccessKey", "iam:ListUsers"}},
			1,
		},
		{
			"two combos present at once",
			Sorted{AWS: []string{"iam:PassRole", "lambda:CreateFunction", "iam:CreateAccessKey", "iam:ListUsers"}},
			2,
		},
		{
			"empty bag",
			Sorted{},
			0,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := findEscalationCombos(tt.bag)
			if len(got) != tt.want {
				t.Errorf("findEscalationCombos() = %v (len %d), want len %d", got, len(got), tt.want)
			}
		})
	}
}

func TestEscalationAWSServiceWildcards_DerivedFromEscalationAWS(t *testing.T) {
	t.Parallel()

	if !escalationAWSServiceWildcards["iam:*"] {
		t.Error(`escalationAWSServiceWildcards["iam:*"] = false, want true (iam: has escalation-class actions)`)
	}
	if !escalationAWSServiceWildcards["sts:*"] {
		t.Error(`escalationAWSServiceWildcards["sts:*"] = false, want true (sts:AssumeRole is escalation-class)`)
	}
	if escalationAWSServiceWildcards["s3:*"] {
		t.Error(`escalationAWSServiceWildcards["s3:*"] = true, want false (s3 has no escalation-class actions)`)
	}
}

func TestFindInstanceIdentity(t *testing.T) {
	t.Parallel()

	got := findInstanceIdentity(Sorted{
		AWS: []string{"ssm:SendCommand", "ssm:CreateAssociation", "ssm:CreateDocument", "s3:GetObject"},
		GCP: []string{"compute.instances.setMetadata", "storage.objects.get"},
	})

	if len(got.AWS) != 2 {
		t.Errorf("AWS = %v, want ssm:SendCommand and ssm:CreateAssociation", got.AWS)
	}

	if len(got.GCP) != 1 || got.GCP[0] != "compute.instances.setMetadata" {
		t.Errorf("GCP = %v, want [compute.instances.setMetadata]", got.GCP)
	}

	if len(got.Combos) != 1 {
		t.Errorf("Combos = %v, want one (CreateAssociation + CreateDocument)", got.Combos)
	}

	if !findInstanceIdentity(Sorted{AWS: []string{"s3:GetObject"}}).empty() {
		t.Error("unrelated permissions should yield an empty set")
	}
}

// Instance-identity permissions are warn-only: they must never be classed as
// owner-equivalent, or ordinary VM deploys would fail --strict.
func TestInstanceIdentity_NotOwnerEquivalent(t *testing.T) {
	t.Parallel()

	bag := Sorted{
		AWS: []string{"ssm:SendCommand", "ec2:ModifyInstanceAttribute", "ssm:CreateAssociation", "ssm:CreateDocument"},
		GCP: []string{"compute.instances.setMetadata", "osconfig.patchJobs.exec"},
	}

	if !findEscalation(bag).empty() {
		t.Errorf("findEscalation(%v) = %v, want empty", bag, findEscalation(bag))
	}

	if len(findEscalationCombos(bag)) != 0 {
		t.Error("instance-identity combo leaked into escalationComboAWS")
	}

	for _, svc := range []string{"ssm:*", "ec2:*"} {
		if escalationAWSServiceWildcards[svc] {
			t.Errorf("escalationAWSServiceWildcards[%q] = true, want false", svc)
		}
	}
}
