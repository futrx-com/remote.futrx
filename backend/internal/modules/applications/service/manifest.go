package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"reflect"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// applicationManifestSchema is the declarative application.json surface. It
// intentionally excludes Private, Source, Container, and Skills: those values are
// derived from the catalog/package contents and a manifest cannot set them.
// Keeping this schema separate also makes adding a new manifest field an
// explicit compatibility decision instead of exposing every field later added
// to the service model automatically.
type applicationManifestSchema struct {
	GloballyInstalledInsideContainers bool `json:"globallyInstalledInsideContainers"`

	HostTools     []HostTool                 `json:"hostTools,omitempty"`
	ID            string                     `json:"id"`
	Name          string                     `json:"name"`
	Description   string                     `json:"description,omitempty"`
	Category      string                     `json:"category,omitempty"`
	Version       string                     `json:"version,omitempty"`
	Icon          string                     `json:"icon,omitempty"`
	Scopes        []applications.Scope       `json:"scopes"`
	Port          Port                       `json:"port"`
	Env           []EnvVar                   `json:"env,omitempty"`
	Service       *ApplicationService        `json:"service,omitempty"`
	Web           *ApplicationWeb            `json:"web,omitempty"`
	FutrxApp      *futrxAppManifest          `json:"futrxApp,omitempty"`
	Socket        *ApplicationSocket         `json:"socket,omitempty"`
	Preinstall    string                     `json:"preinstall,omitempty"`
	Install       string                     `json:"install"`
	Uninstall     string                     `json:"uninstall,omitempty"`
	Healthcheck   Healthcheck                `json:"healthcheck,omitempty"`
	Connection    Connection                 `json:"connection,omitempty"`
	Base          string                     `json:"base,omitempty"`
	UI            *ApplicationUI             `json:"ui,omitempty"`
	Backend       *ApplicationBackend        `json:"backend,omitempty"`
	Publishers    []api.PublisherDeclaration `json:"publishers,omitempty"`
	Subscriptions []api.Subscription         `json:"subscriptions,omitempty"`
	Permissions   []ApplicationPermission    `json:"permissions,omitempty"`
}

// futrxAppManifest is the futrxApp field: an empty object, or a fixed address.
type futrxAppManifest struct {
	Subdomain string `json:"subdomain,omitempty"`
	Port      int    `json:"port,omitempty"`
}

// legacyApplicationManifestSchema preserves the pre-events shape for
// compatibility fixtures. Unknown fields in old manifests must not acquire
// event capabilities through fallback decoding.
type legacyApplicationManifestSchema struct {
	HostTools   []HostTool                `json:"hostTools,omitempty"`
	ID          string                    `json:"id"`
	Name        string                    `json:"name"`
	Description string                    `json:"description,omitempty"`
	Category    string                    `json:"category,omitempty"`
	Version     string                    `json:"version,omitempty"`
	Icon        string                    `json:"icon,omitempty"`
	Source      ApplicationSource         `json:"source,omitempty"`
	Scopes      []applications.Scope      `json:"scopes"`
	Port        Port                      `json:"port"`
	Env         []EnvVar                  `json:"env,omitempty"`
	Service     *ApplicationService       `json:"service,omitempty"`
	Install     string                    `json:"install"`
	Healthcheck Healthcheck               `json:"healthcheck,omitempty"`
	Connection  Connection                `json:"connection,omitempty"`
	Base        string                    `json:"base,omitempty"`
	UI          *ApplicationUI            `json:"ui,omitempty"`
	Backend     *legacyApplicationBackend `json:"backend,omitempty"`
	Container   *ApplicationContainer     `json:"container,omitempty"`
	Skills      []string                  `json:"skills,omitempty"`
}

// legacyApplicationBackend is the backend block of the legacy schema: only
// the access level and the timeout existed then.
type legacyApplicationBackend struct {
	Access    BackendAccess `json:"access,omitempty"`
	TimeoutMS int           `json:"timeoutMs,omitempty"`
}

// ReadApplicationManifest reads a manifest within
// applications.MaxManifestBytes during staging and strict catalog loads.
func ReadApplicationManifest(fsys fs.FS, name string) ([]byte, error) {
	return readBoundedApplicationManifest(fsys, name, applications.MaxManifestBytes)
}

// readPersistedApplicationManifest reproduces the historical 64 MiB archive
// member limit for legacy development fixtures.
func readPersistedApplicationManifest(fsys fs.FS, name string) ([]byte, error) {
	return readBoundedApplicationManifest(fsys, name, 64<<20)
}

// readBoundedApplicationManifest reads name, failing when it holds more than
// maximum bytes.
func readBoundedApplicationManifest(fsys fs.FS, name string, maximum int64) ([]byte, error) {
	file, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	raw, err := io.ReadAll(io.LimitReader(file, maximum+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > maximum {
		return nil, fmt.Errorf("application.json is larger than %d KiB", maximum>>10)
	}
	return raw, nil
}

// decodeApplicationManifest decodes the current manifest schema strictly:
// exactly one JSON value, every field known and spelled exactly, none repeated.
func decodeApplicationManifest(raw []byte, application *Application) error {
	if len(raw) > applications.MaxManifestBytes {
		return fmt.Errorf("application.json is larger than %d KiB", applications.MaxManifestBytes>>10)
	}
	if err := validateManifestJSONShape(raw); err != nil {
		return err
	}

	application.GloballyInstalledInsideContainers = applications.GloballyInstalledInsideContainersDefault
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(application); err != nil {
		return err
	}
	if err := requireJSONEOF(decoder); err != nil {
		return err
	}
	return nil
}

// decodePersistedApplicationManifest tries the strict schema first, then the
// pre-events schema for legacy fixtures. Runtime releases always use strict
// decoding.
func decodePersistedApplicationManifest(raw []byte, application *Application) error {
	var current Application
	if err := decodeApplicationManifest(raw, &current); err == nil {
		*application = current
		return nil
	}

	var legacy legacyApplicationManifestSchema
	if err := json.Unmarshal(raw, &legacy); err != nil {
		return err
	}
	*application = legacy.application()
	return nil
}

// validateManifestJSONShape walks the JSON token stream before decoding it.
// encoding/json otherwise accepts field names case-insensitively and silently
// keeps the last value for a repeated field, either of which could make a
// reviewed declaration and the declaration Remote uses disagree.
func validateManifestJSONShape(raw []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := inspectJSONValue(decoder, "$", reflect.TypeOf(applicationManifestSchema{})); err != nil {
		return err
	}
	return requireJSONEOF(decoder)
}

// inspectJSONValue reads one JSON value at location and checks every object
// key against expected, the Go type the value decodes into.
func inspectJSONValue(decoder *json.Decoder, location string, expected reflect.Type) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	delimiter, ok := token.(json.Delim)
	if !ok {
		return nil
	}

	switch delimiter {
	case '{':
		expected = indirectJSONType(expected)
		var schemaFields map[string]reflect.Type
		var mapElement reflect.Type
		if expected != nil {
			switch expected.Kind() {
			case reflect.Struct:
				schemaFields = jsonStructFields(expected)
			case reflect.Map:
				if expected.Key().Kind() == reflect.String {
					mapElement = expected.Elem()
				}
			}
		}
		seen := make(map[string]struct{})
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return err
			}
			key, ok := keyToken.(string)
			if !ok {
				return fmt.Errorf("object key at %s is not a string", location)
			}
			if _, exists := seen[key]; exists {
				return fmt.Errorf("duplicate JSON field %q at %s", key, location)
			}
			seen[key] = struct{}{}

			var childType reflect.Type
			if expected != nil && expected.Kind() == reflect.Struct {
				var known bool
				childType, known = schemaFields[key]
				if !known {
					return fmt.Errorf("unknown JSON field %q at %s", key, location)
				}
			} else {
				childType = mapElement
			}
			if err := inspectJSONValue(decoder, location+"."+key, childType); err != nil {
				return err
			}
		}
		closing, err := decoder.Token()
		if err != nil {
			return err
		}
		if closing != json.Delim('}') {
			return fmt.Errorf("object at %s has invalid closing delimiter", location)
		}
	case '[':
		expected = indirectJSONType(expected)
		var element reflect.Type
		if expected != nil && (expected.Kind() == reflect.Slice || expected.Kind() == reflect.Array) {
			element = expected.Elem()
		}
		for index := 0; decoder.More(); index++ {
			if err := inspectJSONValue(decoder, fmt.Sprintf("%s[%d]", location, index), element); err != nil {
				return err
			}
		}
		closing, err := decoder.Token()
		if err != nil {
			return err
		}
		if closing != json.Delim(']') {
			return fmt.Errorf("array at %s has invalid closing delimiter", location)
		}
	default:
		return fmt.Errorf("invalid JSON delimiter %q at %s", delimiter, location)
	}
	return nil
}

// indirectJSONType returns the type a pointer type finally points at.
func indirectJSONType(value reflect.Type) reflect.Type {
	for value != nil && value.Kind() == reflect.Pointer {
		value = value.Elem()
	}
	return value
}

// jsonStructFields maps each JSON field name of a struct type to its type.
func jsonStructFields(value reflect.Type) map[string]reflect.Type {
	fields := make(map[string]reflect.Type, value.NumField())
	for i := 0; i < value.NumField(); i++ {
		field := value.Field(i)
		if !field.IsExported() {
			continue
		}
		name := field.Name
		if tag, ok := field.Tag.Lookup("json"); ok {
			name, _, _ = strings.Cut(tag, ",")
			if name == "-" {
				continue
			}
			if name == "" {
				name = field.Name
			}
		}
		fields[name] = field.Type
	}
	return fields
}

// requireJSONEOF fails when the decoder holds anything after the first value.
func requireJSONEOF(decoder *json.Decoder) error {
	var trailing any
	err := decoder.Decode(&trailing)
	if err == io.EOF {
		return nil
	}
	if err != nil {
		return err
	}
	return fmt.Errorf("application.json must contain exactly one JSON value")
}

// application converts a legacy manifest into the current model, leaving out
// every capability the legacy schema did not have.
func (legacy legacyApplicationManifestSchema) application() Application {
	return Application{
		GloballyInstalledInsideContainers: applications.GloballyInstalledInsideContainersDefault,

		HostTools:   legacy.HostTools,
		ID:          legacy.ID,
		Name:        legacy.Name,
		Description: legacy.Description,
		Category:    legacy.Category,
		Version:     legacy.Version,
		Icon:        legacy.Icon,
		Source:      legacy.Source,
		Scopes:      legacy.Scopes,
		Port:        legacy.Port,
		Env:         legacy.Env,
		Service:     legacy.Service,
		Install:     legacy.Install,
		Healthcheck: legacy.Healthcheck,
		Connection:  legacy.Connection,
		Base:        legacy.Base,
		UI:          legacy.UI,
		Backend:     legacy.Backend.application(),
		Container:   legacy.Container,
		Skills:      legacy.Skills,
	}
}

// application converts a legacy backend block, keeping nil as nil.
func (b *legacyApplicationBackend) application() *ApplicationBackend {
	if b == nil {
		return nil
	}
	return &ApplicationBackend{Access: b.Access, TimeoutMS: b.TimeoutMS}
}
