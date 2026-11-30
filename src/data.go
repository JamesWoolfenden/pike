package pike

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/jameswoolfenden/pike/internal/provider"
	"github.com/rs/zerolog/log"
	"github.com/zclconf/go-cty/cty"
)

type fileStringEmptyError struct{}

func (e *fileStringEmptyError) Error() string {
	return "no file provided"
}

// GetResources retrieves all the resources in a tf file.
func GetResources(file string, dirName string) ([]ResourceV2, error) {
	if file == "" {
		return nil, &fileStringEmptyError{}
	}

	temp, err := GetResourceBlocks(file)
	if err != nil {
		return nil, err
	}

	return GetResourcesFromBody(temp, dirName)
}

// GetResourcesFromBody retrieves all the resources from an already parsed tf
// file body, so callers that hold the parse result avoid re-reading the file.
func GetResourcesFromBody(temp *hclsyntax.Body, dirName string) ([]ResourceV2, error) {
	moduleJson, err := GetModuleJson(filepath.Join(dirName, ".terraform", "modules"))

	return extractResources(temp, dirName, moduleJson, err)
}

// extractResources is the body of GetResourcesFromBody with the modules.json lookup
// done by the caller, so a scan reads it once rather than once per file.
func extractResources(temp *hclsyntax.Body, dirName string, moduleJson ModuleJson, moduleErr error) ([]ResourceV2, error) {
	visited := map[string]bool{}
	if abs, err := filepath.Abs(dirName); err == nil {
		visited[abs] = true
	}

	return extractResourcesVisited(temp, dirName, moduleJson, moduleErr, visited)
}

// maxModuleDepth bounds local module nesting during a scan.
const maxModuleDepth = 32

// extractResourcesVisited carries the set of module directories currently being
// expanded, so a module that (directly or indirectly) references itself ends
// the recursion instead of hanging the scan.
func extractResourcesVisited(temp *hclsyntax.Body, dirName string, moduleJson ModuleJson, moduleErr error, visited map[string]bool) ([]ResourceV2, error) {
	var Resources []ResourceV2

	if temp == nil {
		return Resources, nil
	}

	if moduleErr != nil {
		return Resources, moduleErr
	}

	for _, block := range temp.Blocks {
		var resource ResourceV2
		resource.TypeName = block.Type

		switch block.Type {
		case terraform:
			Resources = DetectBackend(resource, block, Resources)
			continue
		case module:
			LocalResources, err := getLocalModules(block, dirName, moduleJson, visited)
			if err == nil {
				Resources = append(LocalResources, Resources...)
			} else {
				log.Info().Err(err).Msg("local module scan failed")
			}
		case "output", "variable", "locals", "provider", "import", "moved", "removed":
			continue
		default:
			// block type not handled
		}

		if block.Labels != nil {
			resource.Name = block.Labels[0]

			if len(block.Labels) > 1 {
				resource.ResourceName = block.Labels[1]
			}
		}

		var attributes []string

		resource.Attributes = GetBlockAttributes(attributes, block)
		resource.AttributeValues = GetBlockAttributeValues(nil, block)
		if len(block.Labels) > 0 {
			resource.Provider = GetHCLType(block.Labels[0])
		} else {
			resource.Provider = "unknown"

			log.Info().Msgf("parsing error for %s", block.Type)
		}

		Resources = append(Resources, resource)
	}

	return Resources, nil
}

// HasAWSDefaultTags reports whether any provider "aws" block in body declares
// a default_tags block, which causes the provider to tag every taggable
// resource even when the resource itself has no tags attribute.
func HasAWSDefaultTags(body *hclsyntax.Body) bool {
	if body == nil {
		return false
	}
	for _, block := range body.Blocks {
		if block.Type != "provider" || len(block.Labels) == 0 || !strings.EqualFold(block.Labels[0], "aws") {
			continue
		}
		for _, inner := range block.Body.Blocks {
			if inner.Type == "default_tags" {
				return true
			}
		}
	}
	return false
}

// ExtractIAMBindings extracts IAM binding resources from parsed HCL blocks.
func ExtractIAMBindings(body *hclsyntax.Body) []IAMBinding {
	var bindings []IAMBinding

	if body == nil {
		return bindings
	}

	for _, block := range body.Blocks {
		// Only process resource blocks
		if block.Type != "resource" {
			continue
		}

		// Check if this is an IAM binding resource type
		if len(block.Labels) == 0 || !isIAMBindingResource(block.Labels[0]) {
			continue
		}

		binding := IAMBinding{
			ResourceType: block.Labels[0],
		}

		// Get resource name from second label
		if len(block.Labels) > 1 {
			binding.ResourceName = block.Labels[1]
		}

		// Extract role and member attribute values
		if block.Body != nil && block.Body.Attributes != nil {
			if roleAttr, exists := block.Body.Attributes["role"]; exists {
				binding.Role = extractStringValue(roleAttr.Expr)
			}
			if memberAttr, exists := block.Body.Attributes["member"]; exists {
				binding.Member = extractStringValue(memberAttr.Expr)
			}
		}

		if binding.Role != "" && binding.Member != "" {
			bindings = append(bindings, binding)
		}
	}

	return bindings
}

// extractStringValue extracts a string value from an HCL expression.
func extractStringValue(expr hclsyntax.Expression) string {
	// Handle template expressions (most common case)
	if templateExpr, ok := expr.(*hclsyntax.TemplateExpr); ok {
		var sb strings.Builder
		for _, part := range templateExpr.Parts {
			if literalExpr, ok := part.(*hclsyntax.LiteralValueExpr); ok {
				if literalExpr.Val.Type() == cty.String {
					sb.WriteString(literalExpr.Val.AsString())
				}
			} else if scopeExpr, ok := part.(*hclsyntax.ScopeTraversalExpr); ok {
				fmt.Fprintf(&sb, "${%s}", traversalToString(scopeExpr.Traversal))
			}
		}
		return sb.String()
	}

	// Handle literal value expressions
	if literalExpr, ok := expr.(*hclsyntax.LiteralValueExpr); ok {
		if literalExpr.Val.Type() != cty.String {
			return ""
		}

		return literalExpr.Val.AsString()
	}

	// Handle scope traversal (variable references)
	if scopeExpr, ok := expr.(*hclsyntax.ScopeTraversalExpr); ok {
		return fmt.Sprintf("${%s}", traversalToString(scopeExpr.Traversal))
	}

	return ""
}

// extractStringList returns the literal string elements of a tuple/list
// expression. Non-literal elements are skipped.
func extractStringList(expr hclsyntax.Expression) []string {
	tuple, ok := expr.(*hclsyntax.TupleConsExpr)
	if !ok {
		return nil
	}
	var out []string
	for _, e := range tuple.Exprs {
		if s := extractStringValue(e); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// traversalToString converts an HCL traversal to a string representation.
func traversalToString(traversal hcl.Traversal) string {
	var parts []string
	for _, traverser := range traversal {
		switch t := traverser.(type) {
		case hcl.TraverseRoot:
			parts = append(parts, t.Name)
		case hcl.TraverseAttr:
			parts = append(parts, t.Name)
		case hcl.TraverseIndex:
			// Handle index access if needed
			parts = append(parts, fmt.Sprintf("[%v]", t.Key))
		}
	}
	return strings.Join(parts, ".")
}

// isIAMBindingResource checks if a resource type is an IAM binding.
func isIAMBindingResource(resourceType string) bool {
	// Check for common pattern: ends with _iam_member or _iam_binding
	if strings.HasSuffix(resourceType, "_iam_member") || strings.HasSuffix(resourceType, "_iam_binding") {
		// Must start with google_ to be a GCP IAM resource
		if strings.HasPrefix(resourceType, "google_") {
			return true
		}
	}

	return false
}

// DetectBackend handles permissions for backend blocks.
func DetectBackend(resource ResourceV2, block *hclsyntax.Block, resources []ResourceV2) []ResourceV2 {
	if resource.TypeName == terraform && block.Body != nil {
		for _, b := range block.Body.Blocks {
			if b.Type != "backend" || len(b.Labels) == 0 {
				continue
			}
			switch b.Labels[0] {
			case "s3":
				resource.Name = "backend"
				resource.Provider = provider.AWS
				resource.Attributes = []string{"s3"}
				return append(resources, resource)
			case "gcs":
				resource.Name = "backend"
				resource.Provider = provider.GCP
				resource.Attributes = []string{"gcs"}
				return append(resources, resource)
			case "azurerm":
				resource.Name = "backend"
				resource.Provider = provider.Azure
				resource.Attributes = []string{"azurerm"}
				return append(resources, resource)
			}
		}
	}
	return resources
}

// GetResourceBlocks breaks down a file into resources.
func GetResourceBlocks(file string) (*hclsyntax.Body, error) {
	temp, err := filepath.Abs(file)
	if err != nil {
		return nil, fmt.Errorf("failed to get absolute path: %w", err)
	}

	src, err := os.ReadFile(temp) // #nosec G304 -- Reading Terraform configuration files from user-specified paths
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}

	return parseSource(src, file)
}

// GetLocalModules return resource from a path.
func GetLocalModules(block *hclsyntax.Block, dirName string, listModulesJson ModuleJson) ([]ResourceV2, error) {
	return getLocalModules(block, dirName, listModulesJson, map[string]bool{})
}

func getLocalModules(block *hclsyntax.Block, dirName string, listModulesJson ModuleJson, visited map[string]bool) ([]ResourceV2, error) {
	var Resources []ResourceV2

	modulePath := GetModulePath(block)

	if modulePath == "" {
		return nil, nil
	}

	// not local
	if strings.Contains(modulePath, "git::") {
		return nil, &gitReferenceError{modulePath}
	}

	// Module is coming from HCP Terraform Cloud
	if strings.HasPrefix(modulePath, "app.terraform.io") {
		modulePath = ReturnLocalAddrFromSource(modulePath, listModulesJson)
	}
	// have the path to the module
	modulePath = filepath.Join(dirName, modulePath)

	absModule, err := filepath.Abs(modulePath)
	if err != nil {
		return nil, err
	}

	if visited[absModule] || len(visited) >= maxModuleDepth {
		log.Info().Msgf("skipping recursive or too deeply nested module %s", modulePath)

		return nil, nil
	}

	visited[absModule] = true
	defer delete(visited, absModule)
	// now process these extras
	ExtraFiles, err := GetTF(modulePath)
	if err != nil {
		log.Info().Msgf("local module scan getTF, %s", err)
	}

	for _, file := range ExtraFiles {
		body, err := GetResourceBlocks(file)
		if err != nil {
			continue
		}

		resource, err := extractResourcesVisited(body, dirName, listModulesJson, nil, visited)
		if err == nil {
			Resources = append(Resources, resource...)
		}
	}

	return Resources, nil
}

// GetModulePath extracts the source location from a module.
func GetModulePath(block *hclsyntax.Block) string {
	var modulePath string

	attributes := block.Body.Attributes
	source, ok := attributes["source"]
	if !ok {
		return ""
	}

	castValue, ok := source.Expr.(*hclsyntax.TemplateExpr)

	if !ok {
		return ""
	}

	parts := castValue.Parts

	for _, part := range parts {
		myPart, ok := part.(*hclsyntax.LiteralValueExpr)

		if !ok {
			return ""
		}

		if !myPart.Val.IsKnown() || myPart.Val.IsNull() || myPart.Val.Type() != cty.String {
			return ""
		}

		modulePath = myPart.Val.AsString()
	}

	return modulePath
}

// GetBlockAttributes walks through a blocks getting all blocks and attributes.
func GetBlockAttributes(attributes []string, block *hclsyntax.Block) []string {
	for _, attribute := range block.Body.Attributes {
		attributes = append(attributes, attribute.Name)
	}

	for _, block := range block.Body.Blocks {
		// Also add in block names

		switch block.Type {
		case "dynamic":
			attributes = append(attributes, block.Labels...)
		case "resource":
			// do nothing
		default:
			attributes = append(attributes, block.Type)
			attributes = GetBlockAttributes(attributes, block)
		}
	}

	return attributes
}

// extractLiteralString returns the value of a plain string literal (or a
// template made only of literal parts). References and interpolations return
// "", since they can never match a mapped value.
func extractLiteralString(expr hclsyntax.Expression) string {
	switch e := expr.(type) {
	case *hclsyntax.LiteralValueExpr:
		if e.Val.Type() == cty.String && e.Val.IsKnown() && !e.Val.IsNull() {
			return e.Val.AsString()
		}
	case *hclsyntax.TemplateExpr:
		var sb strings.Builder

		for _, part := range e.Parts {
			literal, ok := part.(*hclsyntax.LiteralValueExpr)
			if !ok || literal.Val.Type() != cty.String || !literal.Val.IsKnown() || literal.Val.IsNull() {
				return ""
			}

			sb.WriteString(literal.Val.AsString())
		}

		return sb.String()
	}

	return ""
}

// GetBlockAttributeValues walks a block, including nested blocks, collecting the
// literal string values of its attributes, keyed by attribute name. Lists
// contribute each literal element; a scalar string contributes itself. This
// backs permission lookups that depend on an attribute's value rather than just
// its presence (e.g. azurerm_private_endpoint's subresource_names, or
// aws_pricingplanmanager_subscription's approval_mode).
func GetBlockAttributeValues(values map[string][]string, block *hclsyntax.Block) map[string][]string {
	for _, attribute := range block.Body.Attributes {
		list := extractStringList(attribute.Expr)
		if len(list) == 0 {
			if s := extractLiteralString(attribute.Expr); s != "" {
				list = []string{s}
			}
		}

		if len(list) == 0 {
			continue
		}

		if values == nil {
			values = make(map[string][]string)
		}

		values[attribute.Name] = append(values[attribute.Name], list...)
	}

	for _, inner := range block.Body.Blocks {
		if inner.Type == "resource" {
			continue
		}

		values = GetBlockAttributeValues(values, inner)
	}

	return values
}

// GetPermission determines the IAM permissions required and returns a list of permission.
func GetPermission(result ResourceV2) (Sorted, error) {
	var err error

	var myPermission Sorted

	switch result.Provider {
	case provider.AWS:
		myPermission.AWS, err = GetAWSPermissions(result)
		if err != nil {
			log.Error().Err(err).Msg("failed to get AWS permissions")
		}
		myPermission.PlanAWS, _ = getAWSPlanPermissions(result)
	case "oci", "digitalocean", "linode", "helm":
		log.Info().Msgf("provider %s not yet implemented", result.Provider)

		return myPermission, nil
	case provider.Azure, "azuread":
		myPermission.AZURE, err = GetAZUREPermissions(result)
		if err != nil {
			log.Error().Err(err).Msg("failed to get Azure permissions")
		}
		myPermission.PlanAZURE, _ = getAZUREPlanPermissions(result)
	case provider.Google, provider.GCP:
		myPermission.GCP, err = getGCPPermissions(result)
		if err != nil {
			log.Error().Err(err).Msg("failed to get GCP permissions")
		}
		myPermission.PlanGCP, _ = getGCPPlanPermissions(result)
		runtimePerm, err := getGCPRuntimePermissions(result)
		if err != nil {
			log.Error().Err(err).Msg("failed to get GCP runtime permissions")
		}
		if len(runtimePerm.Permissions) > 0 {
			myPermission.RuntimeGCP = []RuntimePermission{runtimePerm}
		}
	case "provider", "random", "main", "ip", "http", "test", "local",
		"archive", "tls", "template", "null", "time", "external", "kubernetes",
		"healthchecksio":
		return myPermission, nil
	default:
		if result.Provider != "" && result.TypeName != "module" {
			log.Info().Msgf("Provider %s was not found", result.Provider)
		} else {
			log.Info().Msgf("Provider %s Type %s not found", result.Provider, result.TypeName)
		}
	}

	return myPermission, err
}

func GetModuleJson(dir string) (ModuleJson, error) {
	return ReadModuleJsonForDir(dir)
}
