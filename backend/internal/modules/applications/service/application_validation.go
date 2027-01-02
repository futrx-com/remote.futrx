package service

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

var (
	serviceNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.@-]*$`)
	environmentPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	identityPattern    = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)
	eventNamePattern   = regexp.MustCompile(`^[a-z0-9]+(?:[.-][a-z0-9]+)*$`)
	// keySegmentPattern is one segment of a permission key, matching the core
	// access vocabulary.
	keySegmentPattern = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
)

// validateApplication enforces the rules a loaded application must meet
// beyond the shape of its manifest.
func validateApplication(application Application) error {
	if len(application.HostTools) > 0 && !application.NeedsContainer() {
		return fmt.Errorf("host tools require a provisioned application")
	}
	if application.Uninstall != "" && !application.NeedsContainer() {
		return fmt.Errorf("uninstall script requires a provisioned application")
	}
	if application.Preinstall != "" && !application.NeedsContainer() {
		return fmt.Errorf("preinstall script requires a provisioned application")
	}
	for _, tool := range application.HostTools {
		if err := tool.Validate(); err != nil {
			return fmt.Errorf("host tool %q: %w", tool.Name, err)
		}
	}

	if application.Name == "" {
		return fmt.Errorf("missing name")
	}
	// Version is what an installed instance is compared against to decide
	// whether its container side must be converged again, so an application
	// without one could never be upgraded in place. It is free text — "8.0", "16",
	// "1.2.3-rc1" — because the only question ever asked of it is whether it
	// differs from what an instance recorded, never which of two is newer.
	if strings.TrimSpace(application.Version) == "" {
		return fmt.Errorf("missing version")
	}
	if len(application.Scopes) == 0 {
		return fmt.Errorf("missing scopes")
	}
	for _, scope := range application.Scopes {
		if !scope.Valid() {
			return fmt.Errorf("invalid scope %q", scope)
		}
	}
	for _, variable := range application.Env {
		if variable.Format != "" && variable.Format != "json" {
			return fmt.Errorf("env %q has unsupported format %q", variable.Key, variable.Format)
		}
		if err := ValidateEnvValue(variable, variable.Default); err != nil {
			return fmt.Errorf("env %q default: %w", variable.Key, err)
		}
	}
	if err := validateService(application); err != nil {
		return err
	}
	if application.Web != nil {
		if !ValidWebSubdomain(application.Web.Subdomain) {
			return fmt.Errorf("web.subdomain must be a lowercase DNS label of at most 63 characters without consecutive hyphens (--)")
		}
		if application.Web.Port < 1024 || application.Web.Port > 65535 ||
			!webScopesReachProjects(application) || application.Service == nil {
			return fmt.Errorf("web.port requires a project-scoped service and a non-privileged port")
		}
	}
	if err := validateFutrxApp(application); err != nil {
		return err
	}
	if application.Socket != nil {
		if application.Socket.Port < 1024 || application.Socket.Port > 65535 ||
			!webScopesReachProjects(application) || application.Service == nil {
			return fmt.Errorf("socket.port requires a project-scoped service and a non-privileged port")
		}
	}
	if err := validateApplicationEvents(application); err != nil {
		return err
	}
	if err := validateApplicationPermissions(application); err != nil {
		return err
	}
	if backend := application.Backend; backend != nil && (backend.Secrets || backend.Mail) {
		if application.SupportsScope(applications.ScopeGlobal) ||
			!declares(application, applications.ReservedActionProjectUse, applications.PermissionScopeProject) {
			field := "backend.mail"
			if backend.Secrets {
				field = "backend.secrets"
			}
			return fmt.Errorf("%s requires a project-only application with project-use", field)
		}
	}
	if !application.NeedsContainer() {
		if application.Port.Internal != 0 || application.Port.DefaultExternal != 0 || application.Healthcheck.Command != "" {
			return fmt.Errorf("port and healthcheck require a container capability")
		}
	} else if application.Port.Internal == 0 && (application.Port.DefaultExternal != 0 || application.Healthcheck.Command != "") {
		return fmt.Errorf("port.defaultExternal and healthcheck require port.internal")
	}
	if application.UI == nil && application.Backend == nil && !application.NeedsContainer() && len(application.Skills) == 0 {
		return fmt.Errorf("application has no infra, backend, futrxApp, ui, or skills")
	}
	return nil
}

// validateFutrxApp checks the address and the capabilities a FutrX app can be
// combined with.
func validateFutrxApp(application Application) error {
	app := application.FutrxApp
	if app == nil {
		return nil
	}
	if application.Web != nil {
		return fmt.Errorf("use web or futrxApp, not both")
	}
	if !webScopesReachProjects(application) {
		return fmt.Errorf("futrxApp requires the project scope")
	}
	if app.Subdomain != "" && !ValidWebSubdomain(app.Subdomain) {
		return fmt.Errorf("futrxApp.subdomain must be a lowercase DNS label of at most 63 characters without consecutive hyphens (--)")
	}
	if app.Port != 0 && (app.Port < 1024 || app.Port > 65535) {
		return fmt.Errorf("futrxApp.port must be a non-privileged port")
	}
	if app.Port != 0 && (app.Port == application.Port.Internal || (application.Socket != nil && app.Port == application.Socket.Port)) {
		return fmt.Errorf("futrxApp.port %d is also used by the application's service", app.Port)
	}
	if strings.HasPrefix(application.ServiceName(), applications.FutrxAppServicePrefix) {
		return fmt.Errorf("service.name cannot start with %q", applications.FutrxAppServicePrefix)
	}
	return nil
}

// webScopesReachProjects reports whether every installation the declared scopes
// can produce is a project instance, which is the only kind the web gateway
// routes to. A global scope qualifies only when its install lands as project
// copies rather than in a dedicated container.
func webScopesReachProjects(application Application) bool {
	project := false
	for _, scope := range application.Scopes {
		switch scope {
		case applications.ScopeProject:
			project = true
		case applications.ScopeGlobal:
			if !application.GloballyInstalledInsideContainers {
				return false
			}
		}
	}
	return project
}

// validateApplicationEvents checks the publishers and subscriptions an
// application declares.
func validateApplicationEvents(application Application) error {
	if (len(application.Publishers) > 0 || len(application.Subscriptions) > 0) && application.Backend == nil {
		return fmt.Errorf("publishers and subscriptions require an application backend")
	}
	if len(application.Publishers) > applications.MaxApplicationPublishers {
		return fmt.Errorf("publishers must not contain more than %d entries", applications.MaxApplicationPublishers)
	}
	if len(application.Subscriptions) > applications.MaxApplicationSubscriptions {
		return fmt.Errorf("subscriptions must not contain more than %d entries", applications.MaxApplicationSubscriptions)
	}

	publishers := make(map[string]bool, len(application.Publishers))
	for _, publisher := range application.Publishers {
		if len(publisher.Name) > applications.MaxLocalPublisherNameBytes {
			return fmt.Errorf("publisher name must not exceed %d bytes", applications.MaxLocalPublisherNameBytes)
		}
		if !validLocalPublisherName(publisher.Name) {
			return fmt.Errorf("publisher name %q must be a local lowercase dotted or hyphenated name", publisher.Name)
		}
		if publishers[publisher.Name] {
			return fmt.Errorf("publisher %q is duplicated", publisher.Name)
		}
		publishers[publisher.Name] = true
		if len(publisher.Events) == 0 {
			return fmt.Errorf("publisher %q must declare at least one event", publisher.Name)
		}
		if len(publisher.Events) > applications.MaxPublisherEvents {
			return fmt.Errorf("publisher %q must not declare more than %d events", publisher.Name, applications.MaxPublisherEvents)
		}
		events := make(map[string]bool, len(publisher.Events))
		for _, event := range publisher.Events {
			if len(event.Name) > applications.MaxEventNameBytes {
				return fmt.Errorf("publisher %q event name must not exceed %d bytes", publisher.Name, applications.MaxEventNameBytes)
			}
			if !eventNamePattern.MatchString(event.Name) {
				return fmt.Errorf("publisher %q event name %q must be lowercase, dotted, or hyphenated", publisher.Name, event.Name)
			}
			if events[event.Name] {
				return fmt.Errorf("publisher %q event %q is duplicated", publisher.Name, event.Name)
			}
			events[event.Name] = true
			if event.Version < 1 {
				return fmt.Errorf("publisher %q event %q version must be at least 1", publisher.Name, event.Name)
			}
			if len(event.Description) > applications.MaxEventDescriptionBytes {
				return fmt.Errorf(
					"publisher %q event %q description must not exceed %d bytes",
					publisher.Name, event.Name, applications.MaxEventDescriptionBytes)
			}
			if strings.ContainsAny(event.Description, "\r\n") {
				return fmt.Errorf("publisher %q event %q description must be one line", publisher.Name, event.Name)
			}
		}
	}

	subscriptions := make(map[string]bool, len(application.Subscriptions))
	for _, subscription := range application.Subscriptions {
		if len(subscription.Publisher) > applications.MaxCanonicalPublisherNameBytes {
			return fmt.Errorf("subscription publisher must not exceed %d bytes", applications.MaxCanonicalPublisherNameBytes)
		}
		if !validSubscriptionPublisher(subscription.Publisher) {
			return fmt.Errorf("subscription publisher %q is not canonical", subscription.Publisher)
		}
		if subscriptions[subscription.Publisher] {
			return fmt.Errorf("subscription publisher %q is duplicated", subscription.Publisher)
		}
		subscriptions[subscription.Publisher] = true
		if len(subscription.Events) == 0 {
			return fmt.Errorf("subscription %q must declare at least one event", subscription.Publisher)
		}
		if len(subscription.Events) > applications.MaxSubscriptionEvents {
			return fmt.Errorf(
				"subscription %q must not declare more than %d events",
				subscription.Publisher, applications.MaxSubscriptionEvents)
		}
		events := make(map[string]bool, len(subscription.Events))
		for _, event := range subscription.Events {
			if len(event) > applications.MaxEventNameBytes {
				return fmt.Errorf(
					"subscription %q event name must not exceed %d bytes",
					subscription.Publisher, applications.MaxEventNameBytes)
			}
			if !eventNamePattern.MatchString(event) {
				return fmt.Errorf("subscription %q event name %q must be lowercase, dotted, or hyphenated", subscription.Publisher, event)
			}
			if events[event] {
				return fmt.Errorf("subscription %q event %q is duplicated", subscription.Publisher, event)
			}
			events[event] = true
			if subscription.Publisher == api.RemoteApplicationsPublisher &&
				!api.IsRemoteApplicationEvent(event) {
				return fmt.Errorf("subscription %q declares unknown event %q", subscription.Publisher, event)
			}
		}
	}
	return nil
}

// validLocalPublisherName reports whether name can be a publisher local to
// an application: never one of the canonical remote or applications names.
func validLocalPublisherName(name string) bool {
	if !eventNamePattern.MatchString(name) {
		return false
	}
	first := name
	if separator := strings.IndexAny(name, ".-"); separator >= 0 {
		first = name[:separator]
	}
	return first != "remote" && first != "applications"
}

// validSubscriptionPublisher reports whether name is a canonical publisher:
// Remote's own, or applications.<id>.<local publisher>.
func validSubscriptionPublisher(name string) bool {
	if name == api.RemoteApplicationsPublisher {
		return true
	}
	rest, ok := strings.CutPrefix(name, "applications.")
	if !ok {
		return false
	}
	applicationID, publisher, ok := strings.Cut(rest, ".")
	return ok && applications.ValidApplicationID(applicationID) && validLocalPublisherName(publisher)
}

// validateService checks the systemd service an application declares.
func validateService(application Application) error {
	service := application.Service
	if service == nil {
		return nil
	}
	if !serviceNamePattern.MatchString(service.Name) || strings.HasSuffix(service.Name, ".service") {
		return fmt.Errorf("service.name must be a valid unit name without the .service suffix")
	}
	if len(service.Command) == 0 || !strings.HasPrefix(service.Command[0], "/") {
		return fmt.Errorf("service.command must start with an absolute executable path")
	}
	for _, argument := range service.Command {
		if strings.ContainsAny(argument, "\x00\r\n") {
			return fmt.Errorf("service.command arguments cannot contain control characters")
		}
	}
	if strings.ContainsAny(service.Description, "\r\n") {
		return fmt.Errorf("service.description must be one line")
	}
	if service.User != "" && !identityPattern.MatchString(service.User) {
		return fmt.Errorf("service.user is invalid")
	}
	if service.Group != "" && !identityPattern.MatchString(service.Group) {
		return fmt.Errorf("service.group is invalid")
	}
	validRestart := map[string]bool{
		"": true, "no": true, "on-success": true, "on-failure": true,
		"on-abnormal": true, "on-watchdog": true, "on-abort": true, "always": true,
	}
	if !validRestart[service.Restart] {
		return fmt.Errorf("service.restart %q is invalid", service.Restart)
	}
	if service.RestartSec < 0 {
		return fmt.Errorf("service.restartSec cannot be negative")
	}
	if protect := service.Hardening.ProtectSystem; protect != "" && protect != "true" && protect != "full" && protect != "strict" {
		return fmt.Errorf("service.hardening.protectSystem %q is invalid", protect)
	}

	declared := make(map[string]bool, len(application.Env))
	for _, variable := range application.Env {
		declared[variable.Key] = true
	}
	targets := make(map[string]bool, len(service.Environment))
	for _, variable := range service.Environment {
		if !environmentPattern.MatchString(variable.Key) {
			return fmt.Errorf("service.environment key %q is invalid", variable.Key)
		}
		if targets[variable.Key] {
			return fmt.Errorf("service.environment key %q is duplicated", variable.Key)
		}
		targets[variable.Key] = true
		if !declared[variable.FromEnv] {
			return fmt.Errorf("service.environment %q references undeclared env %q", variable.Key, variable.FromEnv)
		}
		if variable.Encoding != "base64" {
			return fmt.Errorf("service.environment %q must use base64 encoding", variable.Key)
		}
	}
	return nil
}

// validateApplicationPermissions checks the permissions an application
// declares. Errors name the offending field path.
func validateApplicationPermissions(application Application) error {
	permissions := application.Permissions
	if len(permissions) == 0 {
		return nil
	}
	if len(permissions) > applications.MaxApplicationPermissions {
		return fmt.Errorf("permissions must not contain more than %d entries (got %d)", applications.MaxApplicationPermissions, len(permissions))
	}
	if !keySegmentPattern.MatchString(application.ID) {
		return fmt.Errorf("id %q must be a valid permission key segment when permissions are declared", application.ID)
	}
	hasScope := func(scope applications.Scope) bool {
		for _, declared := range application.Scopes {
			if declared == scope {
				return true
			}
		}
		return false
	}
	seen := make(map[string]bool, len(permissions))
	for i, permission := range permissions {
		field := fmt.Sprintf("permissions[%d]", i)
		if !keySegmentPattern.MatchString(permission.Action) {
			return fmt.Errorf("%s.action %q must be lowercase letters, digits, and single hyphens, starting with a letter", field, permission.Action)
		}
		if seen[permission.Action] {
			return fmt.Errorf("%s.action %q is duplicated", field, permission.Action)
		}
		seen[permission.Action] = true
		if len(string(PermissionKey(application.ID, permission.Action))) > applications.MaxPermissionKeyLength {
			return fmt.Errorf("%s.action %q makes the permission key longer than %d characters", field, permission.Action, applications.MaxPermissionKeyLength)
		}
		description := strings.TrimSpace(permission.Description)
		if description == "" {
			return fmt.Errorf("%s.description is required", field)
		}
		if utf8.RuneCountInString(description) > applications.MaxPermissionDescriptionRunes {
			return fmt.Errorf("%s.description must not exceed %d characters", field, applications.MaxPermissionDescriptionRunes)
		}
		switch permission.Scope {
		case applications.PermissionScopeProject:
			if !hasScope(applications.ScopeProject) {
				return fmt.Errorf("%s.scope %q requires the application to declare the project scope", field, permission.Scope)
			}
		case applications.PermissionScopePlatform:
			if !hasScope(applications.ScopeGlobal) {
				return fmt.Errorf("%s.scope %q requires the application to declare the global scope", field, permission.Scope)
			}
		default:
			return fmt.Errorf("%s.scope %q must be %q or %q", field, permission.Scope, applications.PermissionScopeProject, applications.PermissionScopePlatform)
		}
		switch coreaccess.BaselinePolicy(permission.Baseline) {
		case "", coreaccess.BaselineNone, coreaccess.BaselineAdmin, coreaccess.BaselineAuthenticated:
		case coreaccess.BaselineProjectMember:
			if permission.Scope != applications.PermissionScopeProject {
				return fmt.Errorf("%s.baseline %q requires scope %q", field, permission.Baseline, applications.PermissionScopeProject)
			}
		default:
			return fmt.Errorf("%s.baseline %q must be none, admin, authenticated, or project-member", field, permission.Baseline)
		}
		if permission.Action == applications.ReservedActionProjectUse && permission.Scope != applications.PermissionScopeProject {
			return fmt.Errorf("%s: reserved action %q must use scope %q", field, permission.Action, applications.PermissionScopeProject)
		}
		if permission.Action == applications.ReservedActionPlatformUse && permission.Scope != applications.PermissionScopePlatform {
			return fmt.Errorf("%s: reserved action %q must use scope %q", field, permission.Action, applications.PermissionScopePlatform)
		}
		if !PermissionKey(application.ID, permission.Action).Valid() {
			return fmt.Errorf("%s.action %q does not form a valid permission key", field, permission.Action)
		}
	}
	return nil
}
