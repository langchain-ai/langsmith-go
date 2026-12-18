package agentserver

// Port of the deployment sources in langgraph_cli/deploy.py: which Agent
// Server a deploy targets, where it runs, and the three ways its image gets
// there (LangSmith's registry, a remote build, a registry the customer
// manages).

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
)

const (
	deploymentPlatform         = "linux/amd64"
	nativeAMD64Machine         = "x86_64"
	pushAttempts               = 3
	localBuildTagPrefix        = "langgraph-deploy-tmp"
	customerRegistrySourceName = "external_docker"
	listenerRequiredMarker     = "listener_id' is required"
	listenersShown             = 10
	listenersDocsURL           = "https://docs.langchain.com/langsmith/control-plane#listeners"
	defaultAgentServerType     = "serverless"
	sourceRejectedPrefix       = "'source' must be"
	resourceSpecRequiredMarker = "'source_config.resource_spec' is required"
	hostURLOnADataPlane        = "If --host-url or LANGGRAPH_HOST_URL points at a BYOC data plane, drop it so " +
		"'langsmith agent-server deploy' finds the data plane from your credentials."
	cliBuildsUnsupported = "This LangSmith data plane does not build images for 'langsmith agent-server deploy'. " +
		"Push the image to a registry you manage with --push-to " +
		"<registry>/<repository>, or deploy an image that is already there with " +
		"--image-uri."
	noListeners = "This workspace has no listeners, so --listener-id and --k8s-namespace " +
		"do not apply."
)

var (
	wireDeploymentTypes = map[string]string{"serverless": "dev_zero", "dedicated": "prod"}
	terminalStatuses    = []string{"DEPLOYED", "CREATE_FAILED", "BUILD_FAILED", "DEPLOY_FAILED", "SKIPPED"}
)

// deploymentSelector names the Agent Server to deploy to: by ID, by name, or
// by the logical agent and environment it serves.
type deploymentSelector struct {
	deploymentID string
	name         string
	agentID      string
	environment  string
}

func (s deploymentSelector) byID() bool    { return s.deploymentID != "" }
func (s deploymentSelector) byAgent() bool { return s.agentID != "" }

// agent is the selector as the `agent` of a create request, nil unless it
// selects by agent.
func (s deploymentSelector) agent() map[string]string {
	if !s.byAgent() {
		return nil
	}
	return map[string]string{"agent_id": s.agentID, "environment": s.environment}
}

// selectDeployment is deployment_selector: the ID when there is one, else the
// name.
func selectDeployment(deploymentID, name string) (deploymentSelector, error) {
	if deploymentID != "" {
		return deploymentSelector{deploymentID: deploymentID}, nil
	}
	if name != "" {
		return deploymentSelector{name: name}, nil
	}
	return deploymentSelector{}, usageErrorf("Either --agent-server-id or --name is required.")
}

// listener is a listener in the customer's own cluster that runs Agent
// Servers.
type listener struct {
	id         string
	computeID  string
	namespaces []string
}

func listenerFromResource(resource map[string]any) (listener, error) {
	id := resourceText(resource, "id")
	if id == "" {
		return listener{}, newHostBackendError("The control plane returned a listener without an id.", 0, "")
	}
	out := listener{id: id, computeID: resourceText(resource, "compute_id")}
	computeConfig, _ := resource["compute_config"].(map[string]any)
	namespaces, _ := computeConfig["k8s_namespaces"].([]any)
	for _, namespace := range namespaces {
		out.namespaces = append(out.namespaces, jsonValueText(namespace))
	}
	return out, nil
}

func (l listener) cells() []string {
	return []string{l.id, l.computeID, strings.Join(l.namespaces, ", ")}
}

// placement is where a new Agent Server runs: on a listener, or (the zero
// value) wherever the control plane puts it.
type placement struct {
	listenerID   string
	k8sNamespace string
}

func (p placement) onListener() bool { return p.listenerID != "" }

func (p placement) summary() string {
	return fmt.Sprintf("Deploying through listener %s in namespace %s", p.listenerID, p.k8sNamespace)
}

func (p placement) sourceConfig() map[string]any {
	if !p.onListener() {
		return map[string]any{}
	}
	return map[string]any{
		"listener_id":     p.listenerID,
		"listener_config": map[string]any{"k8s_namespace": p.k8sNamespace},
	}
}

// requestedPlacement is --listener-id and --k8s-namespace, each nil when not
// given.
type requestedPlacement struct {
	listenerID   *string
	k8sNamespace *string
}

func (r requestedPlacement) requested() bool {
	return r.listenerID != nil || r.k8sNamespace != nil
}

func (r requestedPlacement) on(l listener) (placement, error) {
	namespace, err := r.namespace(l)
	if err != nil {
		return placement{}, err
	}
	return placement{listenerID: l.id, k8sNamespace: namespace}, nil
}

// among picks the listener when the workspace has exactly one.
func (r requestedPlacement) among(listeners []listener) (placement, error) {
	if len(listeners) == 0 {
		if r.requested() {
			return placement{}, usageErrorf("%s", noListeners)
		}
		return placement{}, nil
	}
	if len(listeners) > 1 {
		return placement{}, usageErrorf("This workspace has several listeners. Choose one with --listener-id:\n%s", describeListeners(listeners))
	}
	return r.on(listeners[0])
}

func (r requestedPlacement) namespace(l listener) (string, error) {
	if len(l.namespaces) == 0 {
		return "", usageErrorf("Listener %s serves no namespaces. Check its configuration.", l.id)
	}
	if r.k8sNamespace == nil {
		if len(l.namespaces) == 1 {
			return l.namespaces[0], nil
		}
		return "", usageErrorf("Listener %s serves several namespaces. Choose one with --k8s-namespace: %s", l.id, strings.Join(l.namespaces, ", "))
	}
	if !slices.Contains(l.namespaces, *r.k8sNamespace) {
		return "", usageErrorf("Listener %s does not serve namespace '%s'. Choose one of: %s", l.id, *r.k8sNamespace, strings.Join(l.namespaces, ", "))
	}
	return *r.k8sNamespace, nil
}

// storedPlacement is the placement an existing Agent Server reports.
type storedPlacement struct {
	listenerID   *string
	k8sNamespace *string
}

func (s storedPlacement) allows(requested requestedPlacement) bool {
	same := func(asked, stored *string) bool {
		return asked == nil || (stored != nil && *asked == *stored)
	}
	return same(requested.listenerID, s.listenerID) && same(requested.k8sNamespace, s.k8sNamespace)
}

func describeListeners(listeners []listener) string {
	shown := listeners[:min(len(listeners), listenersShown)]
	lines := make([]string, 0, len(shown)+1)
	for _, l := range shown {
		lines = append(lines, fmt.Sprintf("  %s  cluster %s  namespaces: %s", l.id, l.computeID, strings.Join(l.namespaces, ", ")))
	}
	if len(listeners) > len(shown) {
		lines = append(lines, fmt.Sprintf("  ... and %d more", len(listeners)-len(shown)))
	}
	return strings.Join(lines, "\n")
}

// existingDeployment is what a deploy needs to know of an Agent Server that
// is already there.
type existingDeployment struct {
	id string
	// source is "" when the control plane did not report one.
	source string
	// placement and imagePullSecrets are nil when not reported.
	placement        *storedPlacement
	imagePullSecrets *[]string
}

func existingFromResource(deploymentID string, resource map[string]any) existingDeployment {
	source, _ := resource["source"].(string)
	stored, _ := resource["source_config"].(map[string]any)
	return existingDeployment{
		id:               deploymentID,
		source:           source,
		placement:        storedPlacementOf(stored),
		imagePullSecrets: storedImagePullSecrets(stored),
	}
}

func storedPlacementOf(sourceConfig map[string]any) *storedPlacement {
	raw, present := sourceConfig["listener_id"]
	if !present {
		return nil
	}
	stored := &storedPlacement{}
	if raw != nil {
		listenerID, ok := raw.(string)
		if !ok {
			return nil
		}
		stored.listenerID = &listenerID
	}
	listenerConfig, _ := sourceConfig["listener_config"].(map[string]any)
	if namespace, ok := listenerConfig["k8s_namespace"].(string); ok {
		stored.k8sNamespace = &namespace
	}
	return stored
}

func storedImagePullSecrets(sourceConfig map[string]any) *[]string {
	raw, present := sourceConfig["resource_spec"]
	if !present {
		return nil
	}
	names := []string{}
	if !pyTruthyJSON(raw) {
		return &names
	}
	resourceSpec, ok := raw.(map[string]any)
	if !ok {
		return nil
	}
	rawEntries := resourceSpec["image_pull_secrets"]
	if !pyTruthyJSON(rawEntries) {
		return &names
	}
	entries, ok := rawEntries.([]any)
	if !ok {
		return nil
	}
	for _, entry := range entries {
		object, _ := entry.(map[string]any)
		if name, ok := object["name"].(string); ok && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return &names
}

func findDeploymentByName(ctx context.Context, client *hostBackendClient, name string) (*existingDeployment, error) {
	resources, err := client.listDeployments(ctx, deploymentFilters{Name: &name, NameContains: &name})
	if err != nil {
		return nil, err
	}
	for _, resource := range resources {
		if resource["name"] == name && pyTruthyJSON(resource["id"]) {
			found := existingFromResource(jsonValueText(resource["id"]), resource)
			return &found, nil
		}
	}
	return nil, nil
}

// deployContext is one deploy: the Agent Server it targets and what goes
// into it.
type deployContext struct {
	ctx             context.Context
	client          *hostBackendClient
	io              deployIO
	em              deployEmitter
	spec            buildSpec
	verbose         bool
	selector        deploymentSelector
	agentServerType *string
	secrets         []map[string]string
	trackedPackages []string
}

type deployOutcome struct {
	deploymentID string
	result       buildResult
}

// deploymentSource is one way of getting an image into an Agent Server.
type deploymentSource interface {
	run(dc *deployContext) (deployOutcome, error)
}

func fetchDeployment(dc *deployContext, step int) (existingDeployment, int, error) {
	id := dc.selector.deploymentID
	dc.em.step(step, "Using Agent Server "+id)
	resource, err := dc.client.getDeployment(dc.ctx, id)
	if err != nil {
		return existingDeployment{}, 0, dc.client.explain(err)
	}
	return existingFromResource(id, resource), step + 1, nil
}

func findDeployment(dc *deployContext, step int, notFoundMessage string) (*existingDeployment, int, error) {
	var found *existingDeployment
	if selector := dc.selector; selector.byAgent() {
		dc.em.step(step, fmt.Sprintf("Looking up agent '%s' in %s", selector.agentID, selector.environment))
		existing, err := dc.client.listDeployments(dc.ctx, deploymentFilters{AgentID: &selector.agentID, AgentEnvironment: &selector.environment})
		if err != nil {
			return nil, 0, dc.client.explain(err)
		}
		if len(existing) > 1 {
			return nil, 0, fmt.Errorf("This control plane does not filter Agent Servers by agent, so the "+
				"CLI cannot tell which one belongs to '%s' in %s. Deploy by --name instead.", selector.agentID, selector.environment)
		}
		for _, resource := range existing {
			if pyTruthyJSON(resource["id"]) && !pyTruthyJSON(resource["is_preview"]) {
				deployment := existingFromResource(jsonValueText(resource["id"]), resource)
				found = &deployment
				break
			}
		}
	} else {
		dc.em.step(step, fmt.Sprintf("Looking up Agent Server '%s'", selector.name))
		var err error
		if found, err = findDeploymentByName(dc.ctx, dc.client, selector.name); err != nil {
			return nil, 0, dc.client.explain(err)
		}
	}
	if found == nil {
		dc.em.warn(notFoundMessage)
	} else {
		dc.em.info(fmt.Sprintf("Found existing Agent Server (ID: %s)", found.id))
	}
	return found, step + 1, nil
}

type createdDeployment struct {
	id       string
	resource map[string]any
}

func createDeployment(dc *deployContext, step int, source string, sourceConfig, sourceRevisionConfig map[string]any) (createdDeployment, error) {
	agent := dc.selector.agent()
	var name *string
	if agent != nil {
		dc.em.step(step, fmt.Sprintf("Creating Agent Server for agent '%s' in %s", agent["agent_id"], agent["environment"]))
	} else {
		if dc.selector.name != "" {
			name = &dc.selector.name
		}
		dc.em.step(step, fmt.Sprintf("Creating Agent Server '%s'", dc.selector.name))
	}
	created, err := dc.client.createDeployment(dc.ctx, name, source, sourceConfig, sourceRevisionConfig, dc.secrets, agent)
	if err != nil {
		if failure, ok := asHostBackendError(err); ok && agent != nil && failure.Status == 409 {
			return createdDeployment{}, newHostBackendError("This agent already has an Agent Server in this environment.", 409, "")
		}
		return createdDeployment{}, err
	}
	id, _ := created["id"].(string)
	if id == "" {
		return createdDeployment{}, newHostBackendError("POST /v2/deployments succeeded but response missing a valid 'id'", 0, "")
	}
	if agent != nil {
		dc.em.info("Agent Server name: " + jsonValueText(created["name"]))
	}
	dc.em.info("Agent Server ID: " + id)
	return createdDeployment{id: id, resource: created}, nil
}

func unsupportedAgentServerType(label string) error {
	return usageErrorf("This LangSmith data plane does not support %s Agent Servers. Use --agent-server-type dev instead.", label)
}

// requireCLIBuilds returns the data plane's capabilities (nil off a data
// plane), refusing one that cannot build an image for a deploy.
func requireCLIBuilds(ctx context.Context, client *hostBackendClient) (*instanceFlags, error) {
	flags, onDataPlane, err := client.instanceFlags(ctx)
	if err != nil {
		return nil, err
	}
	if !onDataPlane {
		return nil, nil
	}
	if !flags.CLIBuilds {
		return nil, usageErrorf("%s", cliBuildsUnsupported)
	}
	return &flags, nil
}

// dataPlaneDeploymentType is the wire deployment type to ask a data plane
// for, "" for a dev Agent Server.
func dataPlaneDeploymentType(flags instanceFlags, agentServerType *string) (string, error) {
	requested := "dev"
	switch {
	case agentServerType != nil && *agentServerType != "":
		requested = *agentServerType
	case flags.ScaleToZero:
		requested = defaultAgentServerType
	}
	switch requested {
	case "dev":
		return "", nil
	case "serverless":
		if !flags.ScaleToZero {
			return "", unsupportedAgentServerType("serverless (scale to zero)")
		}
		return wireDeploymentTypes["serverless"], nil
	}
	if !flags.Dedicated {
		return "", unsupportedAgentServerType("dedicated")
	}
	return wireDeploymentTypes["dedicated"], nil
}

// newDeploymentSourceConfig is the source_config of an Agent Server whose
// image LangSmith builds or stores.
func newDeploymentSourceConfig(flags *instanceFlags, agentServerType *string) (map[string]any, error) {
	if flags == nil {
		requested := defaultAgentServerType
		if agentServerType != nil && *agentServerType != "" {
			requested = *agentServerType
		}
		if wire, ok := wireDeploymentTypes[requested]; ok {
			requested = wire
		}
		return map[string]any{"deployment_type": requested}, nil
	}
	deploymentType, err := dataPlaneDeploymentType(*flags, agentServerType)
	if err != nil {
		return nil, err
	}
	switch deploymentType {
	case "":
		return map[string]any{"resource_spec": map[string]any{}}, nil
	case wireDeploymentTypes["dedicated"]:
		return map[string]any{"resource_spec": nil, "deployment_type": deploymentType}, nil
	}
	return map[string]any{"resource_spec": map[string]any{}, "deployment_type": deploymentType}, nil
}

func withHint(failure *hostBackendError, hint string) error {
	return newHostBackendError(failure.Message+"\n"+hint, failure.Status, failure.Detail)
}

func listenerRequiredError(remedy string) error {
	return usageErrorf("This workspace deploys through a listener in your own cluster. %s\nLearn about listeners: %s", remedy, listenersDocsURL)
}

func needsAListener(failure *hostBackendError) bool {
	text := failure.Detail
	if text == "" {
		text = failure.Message
	}
	return failure.Status == 400 && strings.Contains(text, listenerRequiredMarker)
}

// resolveOrCreate finds the Agent Server a build goes to, creating it when
// the selector matches none.
func resolveOrCreate(dc *deployContext, source, notFoundMessage string) (string, int, error) {
	var (
		existing *existingDeployment
		step     int
		err      error
	)
	if dc.selector.byID() {
		var fetched existingDeployment
		fetched, step, err = fetchDeployment(dc, 1)
		existing = &fetched
	} else {
		existing, step, err = findDeployment(dc, 1, notFoundMessage)
	}
	if err != nil {
		return "", 0, err
	}
	flags, err := requireCLIBuilds(dc.ctx, dc.client)
	if err != nil {
		return "", 0, err
	}
	if existing != nil {
		return existing.id, step, nil
	}
	sourceConfig, err := newDeploymentSourceConfig(flags, dc.agentServerType)
	if err != nil {
		return "", 0, err
	}
	created, err := createDeployment(dc, step, source, sourceConfig, map[string]any{})
	if err != nil {
		failure, ok := asHostBackendError(err)
		if !ok {
			return "", 0, err
		}
		switch {
		case failure.Status == 400 && failure.Detail == "Scale to zero deployments are not supported in AWS environments":
			return "", 0, withHint(failure, "Use --agent-server-type dev instead.")
		case failure.Status == 400 && strings.HasPrefix(failure.Detail, sourceRejectedPrefix):
			return "", 0, withHint(failure, cliBuildsUnsupported)
		case failure.Status == 400 && strings.Contains(failure.Detail, resourceSpecRequiredMarker):
			return "", 0, withHint(failure, hostURLOnADataPlane)
		case needsAListener(failure):
			return "", 0, listenerRequiredError("The image has to come from a registry you manage, so re-run with --push-to <registry>/<repository>.")
		}
		return "", 0, err
	}
	return created.id, step + 1, nil
}

func availableListeners(dc *deployContext) ([]listener, error) {
	resources, err := dc.client.listListeners(dc.ctx)
	if err != nil {
		return nil, dc.client.explain(err)
	}
	listeners := make([]listener, 0, len(resources))
	for _, resource := range resources {
		l, err := listenerFromResource(resource)
		if err != nil {
			return nil, err
		}
		listeners = append(listeners, l)
	}
	return listeners, nil
}

func requestedListener(dc *deployContext, listenerID string) (listener, error) {
	resource, err := dc.client.getListener(dc.ctx, listenerID)
	if err != nil {
		err = dc.client.explain(err)
		failure, ok := asHostBackendError(err)
		if !ok || (failure.Status != 404 && failure.Status != 422) {
			return listener{}, err
		}
		available, err := availableListeners(dc)
		if err != nil {
			return listener{}, err
		}
		if len(available) == 0 {
			return listener{}, usageErrorf("%s", noListeners)
		}
		return listener{}, usageErrorf("Listener %s was not found in this workspace. Available listeners:\n%s", listenerID, describeListeners(available))
	}
	return listenerFromResource(resource)
}

// managedRegistrySource builds locally (or takes a local image) and pushes
// to the registry LangSmith hosts.
type managedRegistrySource struct {
	prebuiltImage string
	imageName     string
	tag           string
}

func (s managedRegistrySource) run(dc *deployContext) (deployOutcome, error) {
	deploymentID, step, err := resolveOrCreate(dc, "internal_docker", "No Agent Server found. Will create after build.")
	if err != nil {
		return deployOutcome{}, err
	}
	result, err := runLocalBuild(dc, deploymentID, step, s)
	return deployOutcome{deploymentID, result}, err
}

// remoteBuildSource uploads the project and has LangSmith build it.
type remoteBuildSource struct{}

func (remoteBuildSource) run(dc *deployContext) (deployOutcome, error) {
	deploymentID, step, err := resolveOrCreate(dc, "internal_source", "No Agent Server found. Will create.")
	if err != nil {
		return deployOutcome{}, err
	}
	result, err := runRemoteBuild(dc, deploymentID, step)
	return deployOutcome{deploymentID, result}, err
}

// imageSource is the image of a customer-registry deploy: publishedURI when
// it is already in the registry, else reference, built here or retagged from
// prebuiltImage, then pushed.
type imageSource struct {
	publishedURI  string
	reference     imageReference
	prebuiltImage string
}

func resourceSpec(imagePullSecrets []string) map[string]any {
	if len(imagePullSecrets) == 0 {
		return map[string]any{}
	}
	entries := make([]map[string]any, len(imagePullSecrets))
	for i, name := range imagePullSecrets {
		entries[i] = map[string]any{"name": name}
	}
	return map[string]any{"image_pull_secrets": entries}
}

// k8sSecretName mirrors the control plane's own check of a secret's name (a
// Kubernetes DNS subdomain), so a bad one is refused before a build and push.
var k8sSecretName = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*$`)

func placementRefusal(stored *storedPlacement) string {
	switch {
	case stored == nil:
		return "already exists, so drop --listener-id and --k8s-namespace"
	case stored.listenerID == nil:
		return "was created without a listener, so drop --listener-id and --k8s-namespace"
	case stored.k8sNamespace == nil:
		return fmt.Sprintf("runs on listener %s, but its namespace was not reported, so pass --listener-id %s without --k8s-namespace, or drop both flags",
			*stored.listenerID, *stored.listenerID)
	}
	return fmt.Sprintf("runs on listener %s in namespace %s, so pass those values or drop --listener-id and --k8s-namespace",
		*stored.listenerID, *stored.k8sNamespace)
}

func pullSecretsRefusal(stored *[]string) string {
	const remedy = "drop --image-pull-secret and update resource_spec through the API or the LangSmith UI instead"
	if stored == nil {
		return "already exists, so " + remedy
	}
	held := strings.Join(*stored, ", ")
	if held == "" {
		held = "no image pull secrets"
	}
	return fmt.Sprintf("uses %s, so pass the same secrets or %s", held, remedy)
}

// createOnlySettings are the settings that are fixed when an Agent Server is
// created.
type createOnlySettings struct {
	placement        requestedPlacement
	imagePullSecrets []string
}

func newCreateOnlySettings(placement requestedPlacement, imagePullSecrets []string) (createOnlySettings, error) {
	for _, name := range imagePullSecrets {
		if len(name) > 253 || !k8sSecretName.MatchString(name) || strings.HasSuffix(name, "\n") {
			return createOnlySettings{}, usageErrorf("--image-pull-secret %s is not a valid Kubernetes "+
				"secret name (lowercase alphanumeric characters, '-', or '.' only, max 253 characters).", pyRepr(name))
		}
	}
	return createOnlySettings{placement: placement, imagePullSecrets: imagePullSecrets}, nil
}

func (s createOnlySettings) requested() bool {
	return s.placement.requested() || len(s.imagePullSecrets) > 0
}

func (s createOnlySettings) ensureCreatable(pushTo, imageURI *string) error {
	if pushTo == nil && imageURI == nil && s.requested() {
		return usageErrorf("--listener-id, --k8s-namespace, and --image-pull-secret only " +
			"apply when creating an Agent Server with --push-to or --image-uri.")
	}
	return nil
}

func (s createOnlySettings) ensureUnchanged(existing existingDeployment) error {
	if s.placement.requested() && !(existing.placement != nil && existing.placement.allows(s.placement)) {
		return usageErrorf("Listener and namespace are fixed when an Agent Server is "+
			"created. Agent Server %s %s, or create a new Agent "+
			"Server with a different --name.", existing.id, placementRefusal(existing.placement))
	}
	if len(s.imagePullSecrets) > 0 {
		asked := slices.Clone(s.imagePullSecrets)
		sort.Strings(asked)
		asked = slices.Compact(asked)
		if existing.imagePullSecrets == nil || !slices.Equal(asked, *existing.imagePullSecrets) {
			return usageErrorf("langsmith agent-server deploy does not update image pull secrets on an "+
				"existing Agent Server. Agent Server %s %s, or create a new "+
				"Agent Server with a different --name.", existing.id, pullSecretsRefusal(existing.imagePullSecrets))
		}
	}
	return nil
}

// customerRegistrySource deploys an image from a registry the customer
// manages, pushing it there first unless it is already published.
type customerRegistrySource struct {
	image      imageSource
	createOnly createOnlySettings
}

func (s customerRegistrySource) run(dc *deployContext) (deployOutcome, error) {
	if dc.selector.byID() {
		existing, step, err := fetchDeployment(dc, 1)
		if err != nil {
			return deployOutcome{}, err
		}
		return s.update(dc, existing, step)
	}
	found, step, err := findDeployment(dc, 1, "No Agent Server found. Will create after push.")
	if err != nil {
		return deployOutcome{}, err
	}
	if found != nil {
		return s.update(dc, *found, step)
	}
	return s.create(dc, step)
}

func (s customerRegistrySource) update(dc *deployContext, existing existingDeployment, step int) (deployOutcome, error) {
	if existing.source != customerRegistrySourceName {
		return deployOutcome{}, usageErrorf("Agent Server %s was not created from an external image "+
			"and cannot be updated with --push-to or --image-uri. Run without "+
			"either flag to keep its current build mode, or use a different "+
			"--name to create a new Agent Server.", existing.id)
	}
	if err := s.createOnly.ensureUnchanged(existing); err != nil {
		return deployOutcome{}, err
	}
	imageURI, step, err := s.publish(dc, step)
	if err != nil {
		return deployOutcome{}, err
	}
	dc.em.step(step, "Updating Agent Server "+existing.id)
	updated, err := dc.client.updateDeployment(dc.ctx, existing.id, imageURI, "", dc.secrets, dc.trackedPackages)
	if err != nil {
		return deployOutcome{}, err
	}
	return deployOutcome{existing.id, imageRevisionResult(updated, "Agent Server updated")}, nil
}

func (s customerRegistrySource) resolvePlacement(dc *deployContext) (placement, error) {
	requested := s.createOnly.placement
	if requested.listenerID != nil {
		l, err := requestedListener(dc, *requested.listenerID)
		if err != nil {
			return placement{}, err
		}
		return requested.on(l)
	}
	if !(dc.client.endpoints.isCloud() || requested.requested()) {
		return placement{}, nil
	}
	listeners, err := availableListeners(dc)
	if err != nil {
		return placement{}, err
	}
	return requested.among(listeners)
}

// deploymentTypeConfig is the requested type for a data plane's own
// operator, which is the only thing that runs typed Agent Servers: a listener
// does not.
func (s customerRegistrySource) deploymentTypeConfig(dc *deployContext, where placement) (map[string]any, error) {
	if dc.agentServerType == nil || where.onListener() {
		return map[string]any{}, nil
	}
	flags, onDataPlane, err := dc.client.instanceFlags(dc.ctx)
	if err != nil || !onDataPlane {
		return map[string]any{}, err
	}
	deploymentType, err := dataPlaneDeploymentType(flags, dc.agentServerType)
	if err != nil || deploymentType == "" {
		return map[string]any{}, err
	}
	return map[string]any{"deployment_type": deploymentType}, nil
}

func (s customerRegistrySource) create(dc *deployContext, step int) (deployOutcome, error) {
	where, err := s.resolvePlacement(dc)
	if err != nil {
		return deployOutcome{}, err
	}
	if where.onListener() {
		dc.em.info(where.summary())
	}
	sourceConfig := map[string]any{"resource_spec": resourceSpec(s.createOnly.imagePullSecrets)}
	for key, value := range where.sourceConfig() {
		sourceConfig[key] = value
	}
	typeConfig, err := s.deploymentTypeConfig(dc, where)
	if err != nil {
		return deployOutcome{}, err
	}
	for key, value := range typeConfig {
		sourceConfig[key] = value
	}
	imageURI, step, err := s.publish(dc, step)
	if err != nil {
		return deployOutcome{}, err
	}
	created, err := createDeployment(dc, step, customerRegistrySourceName, sourceConfig, map[string]any{"image_uri": imageURI})
	if err != nil {
		if failure, ok := asHostBackendError(err); ok && needsAListener(failure) {
			reason := failure.Detail
			if reason == "" {
				reason = failure.Message
			}
			return deployOutcome{}, listenerRequiredError("Re-run with --listener-id and --k8s-namespace.\n" + reason)
		}
		return deployOutcome{}, err
	}
	return deployOutcome{created.id, imageRevisionResult(created.resource, "Agent Server created")}, nil
}

// publish returns the image to deploy, building or retagging and pushing it
// first unless it is already in the registry.
func (s customerRegistrySource) publish(dc *deployContext, step int) (string, int, error) {
	if s.image.publishedURI != "" {
		return s.image.publishedURI, step, nil
	}
	image := s.image.reference.String()
	runner := dc.io.runner()
	if prebuilt := s.image.prebuiltImage; prebuilt != "" {
		dc.em.step(step, "Validating image "+prebuilt)
		if err := validatePrebuiltImage(dc, runner, prebuilt); err != nil {
			return "", 0, err
		}
		if _, _, err := runner.Exec(dc.ctx, ExecOptions{Verbose: dc.verbose}, "docker", "tag", prebuilt, image); err != nil {
			return "", 0, err
		}
	} else {
		dc.em.step(step, "Building image "+image)
		if err := buildImage(dc, runner, image); err != nil {
			return "", 0, err
		}
	}
	step++
	dc.em.step(step, "Pushing image "+image)
	if err := pushImage(dc, runner, image, []string{"docker"}); err != nil {
		return "", 0, err
	}
	step++
	digest, err := resolvePushedImageDigest(dc, runner, image)
	return digest, step, err
}

// canBuildLocally is CanBuildLocally. Tests replace it.
var canBuildLocally = CanBuildLocally

func requireLocalDocker(ctx context.Context) error {
	if supported, reason := canBuildLocally(ctx); !supported {
		if reason == "" {
			reason = "Unable to build locally."
		}
		return usageErrorf("%s", reason)
	}
	return nil
}

// pushReference is --push-to with its tag: its own, or --tag, or "latest".
func pushReference(pushTo string, tag *string) (imageReference, error) {
	reference, err := parseImageReference(pushTo)
	if err != nil {
		return imageReference{}, usageErrorf("--push-to takes a repository with an optional tag, not a digest.")
	}
	if reference.hasTag && tag != nil {
		return imageReference{}, usageErrorf("--push-to already includes a tag; do not combine it with --tag.")
	}
	if reference.hasTag {
		return reference, nil
	}
	normalized, err := normalizeImageTag(stringOr(tag, ""))
	if err != nil {
		return imageReference{}, err
	}
	return reference.withTag(normalized), nil
}

func stringOr(value *string, fallback string) string {
	if value == nil {
		return fallback
	}
	return *value
}

func validateImageURI(imageURI string) (string, error) {
	value := pyStrip(imageURI)
	if value == "" {
		return "", usageErrorf("--image-uri must not be empty.")
	}
	if !strings.Contains(value, digestSeparator) {
		return "", usageErrorf("--image-uri must pin a digest, e.g. "+
			"repository%s<sha256 hex>. Kubernetes can cache "+
			"images by tag, so redeploying a mutable tag may silently keep "+
			"running the previous image.", digestSeparator)
	}
	return value, nil
}

// resolveBuildMode decides between a remote and a local build. remote is
// --remote/--no-remote, nil when neither was given. It returns whether to
// build remotely and, when Docker cannot build here, why.
func resolveBuildMode(ctx context.Context, remote *bool, forceLocal bool) (useRemote bool, localBuildError string, err error) {
	if forceLocal {
		return false, "", nil
	}
	supported, reason := canBuildLocally(ctx)
	switch {
	case remote == nil:
		return !supported, reason, nil
	case *remote:
		return true, reason, nil
	case !supported:
		if reason == "" {
			reason = "Unable to build locally."
		}
		return false, "", usageErrorf("%s\n\nOr re-run with --remote to use remote builds.", reason)
	}
	return false, "", nil
}

// sourceFlags are the flags that choose how the image gets to the Agent
// Server. A nil pointer is a flag that was not given.
type sourceFlags struct {
	pushTo           *string
	image            *string
	imageURI         *string
	imageName        string
	tag              *string
	remote           *bool
	placement        requestedPlacement
	imagePullSecrets []string
}

func selectSource(ctx context.Context, em deployEmitter, flags sourceFlags) (deploymentSource, error) {
	createOnly, err := newCreateOnlySettings(flags.placement, flags.imagePullSecrets)
	if err != nil {
		return nil, err
	}
	if err := createOnly.ensureCreatable(flags.pushTo, flags.imageURI); err != nil {
		return nil, err
	}
	if flags.imageURI != nil {
		switch {
		case flags.pushTo != nil:
			return nil, usageErrorf("--image-uri cannot be combined with --push-to.")
		case flags.image != nil:
			return nil, usageErrorf("--image-uri cannot be combined with --image.")
		case flags.tag != nil:
			return nil, usageErrorf("--image-uri cannot be combined with --tag.")
		case flags.remote != nil:
			return nil, usageErrorf("--image-uri cannot be combined with --remote.")
		}
		uri, err := validateImageURI(*flags.imageURI)
		if err != nil {
			return nil, err
		}
		return customerRegistrySource{image: imageSource{publishedURI: uri}, createOnly: createOnly}, nil
	}
	if flags.pushTo != nil {
		if flags.remote != nil && *flags.remote {
			return nil, usageErrorf("--push-to cannot be combined with --remote.")
		}
		reference, err := pushReference(*flags.pushTo, flags.tag)
		if err != nil {
			return nil, err
		}
		if flags.image == nil {
			if err := requireLocalDocker(ctx); err != nil {
				return nil, err
			}
		}
		return customerRegistrySource{
			image:      imageSource{reference: reference, prebuiltImage: stringOr(flags.image, "")},
			createOnly: createOnly,
		}, nil
	}
	image := stringOr(flags.image, "")
	if image != "" && flags.remote != nil && *flags.remote {
		return nil, usageErrorf("--image cannot be combined with --remote builds.")
	}
	useRemote, localBuildError, err := resolveBuildMode(ctx, flags.remote, flags.image != nil)
	if err != nil {
		return nil, err
	}
	if !useRemote {
		tag, err := normalizeImageTag(stringOr(flags.tag, ""))
		if err != nil {
			return nil, err
		}
		return managedRegistrySource{prebuiltImage: image, imageName: flags.imageName, tag: tag}, nil
	}
	if flags.remote == nil && localBuildError != "" {
		em.note(localBuildError + "\nUsing remote build instead.")
		em.note("")
	}
	return remoteBuildSource{}, nil
}
