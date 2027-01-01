package tests

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	coreevents "github.com/futrx-com/remote.futrx.com/internal/core/events"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/integration/backendhost"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	runservice "github.com/futrx-com/remote.futrx.com/internal/modules/run/service"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// svcBackendSource serves one backend source tree for every application.
type svcBackendSource struct{ source fs.FS }

func (c svcBackendSource) BackendSource(string) (fs.FS, bool) { return c.source, true }

// svcSourceCatalog is a catalog of one application with a host backend: it
// is both the service's registry and the backend host's source of truth, as
// the container-image catalog is in production.
type svcSourceCatalog struct {
	application service.Application
	source      fs.FS
}

func (c svcSourceCatalog) List() []service.Application { return []service.Application{c.application} }

func (c svcSourceCatalog) Get(id string) (service.Application, bool) {
	return c.application, id == c.application.ID
}

func (svcSourceCatalog) UIAsset(string, string) ([]byte, bool) { return nil, false }

func (c svcSourceCatalog) BackendSource(id string) (fs.FS, bool) {
	return c.source, id == c.application.ID
}

// svcGoTool finds the compiler for the development host used by these tests.
func svcGoTool() (string, error) {
	if configured := strings.TrimSpace(os.Getenv("REMOTE_APPLICATION_GO")); configured != "" {
		if _, err := os.Stat(configured); err != nil {
			return "", err
		}
		return configured, nil
	}
	if path, err := exec.LookPath("go"); err == nil {
		return path, nil
	}
	for _, candidate := range []string{"/usr/local/go/bin/go", "/usr/lib/go/bin/go"} {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, nil
		}
	}
	return "", errors.New("no Go toolchain found")
}

var (
	svcGoCacheOnce sync.Once
	svcGoCache     string
)

// svcNewBackendHost builds a process host that compiles with the real
// toolchain, skipping the test in -short mode or without one. Its build cache
// is the toolchain's own GOCACHE, so a fresh root does not recompile the SDK.
func svcNewBackendHost(t *testing.T, catalog backendhost.SourceCatalog, options backendhost.Options) *backendhost.Host {
	t.Helper()
	if testing.Short() {
		t.Skip("compiles a backend with the Go toolchain")
	}
	tool, err := svcGoTool()
	if err != nil {
		t.Skipf("no Go toolchain available: %v", err)
	}
	root := t.TempDir()
	svcGoCacheOnce.Do(func() {
		output, err := exec.Command(tool, "env", "GOCACHE").Output()
		if dir := strings.TrimSpace(string(output)); err == nil && filepath.IsAbs(dir) {
			svcGoCache = dir
		}
	})
	if svcGoCache != "" {
		if err := os.Symlink(svcGoCache, filepath.Join(root, "build-cache")); err != nil {
			t.Fatalf("share the Go build cache: %v", err)
		}
	}
	options.GoTool = os.Getenv("REMOTE_APPLICATION_GO")
	options.Environ = os.Environ
	host := backendhost.NewDevelopment(root, catalog, options)
	t.Cleanup(host.Shutdown)
	return host
}

const svcAgentBackendMain = `package main
import("encoding/json";"context";"errors";"github.com/futrx-com/remote.futrx.com/pkg/applications";"github.com/futrx-com/remote.futrx.com/pkg/applications/rpc")
type backend struct{turns applications.AgentTurns}
func main(){rpc.ServeWithRuntime(func(r applications.Runtime)applications.Backend{return &backend{turns:r.AgentTurns}})}
func(b *backend) Describe()(applications.Descriptor,error){return applications.Descriptor{APIVersion:applications.APIVersion},nil}
func(b *backend) Init(applications.Instance)error{return nil}
func(b *backend) Handle(r applications.Request)(applications.Response,error){
 if r.Path=="read"{turn,err:=b.turns.Read(applications.AgentTurnQuery{RequestID:"job"});if errors.Is(err,applications.ErrAgentTurnNotFound){return applications.JSON(404,"missing"),nil};if err!=nil{return applications.Response{},err};return applications.JSON(200,turn),nil}
 var request applications.AgentTurnRequest;if err:=json.Unmarshal(r.Body,&request);err!=nil{return applications.Response{},err}
 if r.Path=="stream"{
  var text string
  turn,err:=b.turns.(applications.AgentStreamer).Stream(context.Background(),request,func(e applications.AgentStreamEvent)(applications.AgentToolResult,error){
   if e.Type=="delta"{text+=e.Text}
   if e.Type=="tool_call"&&e.Name=="lookup"{return applications.AgentToolResult{Output:"tool reply"},nil}
   return applications.AgentToolResult{},nil
  })
  if err!=nil{return applications.Response{},err}
  return applications.JSON(200,text+" "+turn.Output),nil
 }
 turn,err:=b.turns.Start(request);if errors.Is(err,applications.ErrAgentAccess){return applications.JSON(403,"denied"),nil};if err!=nil{return applications.Response{},err};return applications.JSON(200,turn),nil
}`

type streamFactory struct{ turns api.AgentTurns }

func (f streamFactory) AgentTurnsForInstance(string) api.AgentTurns { return f.turns }

type streamStub struct{ api.AgentTurns }

func (streamStub) Stream(ctx context.Context, in api.AgentTurnRequest, handle api.AgentStreamHandler) (api.AgentTurn, error) {
	if in.Overrides == nil || in.Overrides.SystemPrompt != "custom" || len(in.Overrides.Tools) != 1 {
		return api.AgentTurn{}, errors.New("lost overrides")
	}
	if _, err := handle(api.AgentStreamEvent{Type: "delta", Text: "before"}); err != nil {
		return api.AgentTurn{}, err
	}
	res, err := handle(api.AgentStreamEvent{Type: "tool_call", Name: "lookup"})
	if err != nil {
		return api.AgentTurn{}, err
	}
	if res.Output != "tool reply" {
		return api.AgentTurn{}, errors.New("lost tool reply")
	}
	if _, err := handle(api.AgentStreamEvent{Type: "delta", Text: "after"}); err != nil {
		return api.AgentTurn{}, err
	}
	return api.AgentTurn{Status: "succeeded", Output: "done"}, nil
}

func TestIndependentApplicationStartsAndReadsThroughGeneratedSDK(t *testing.T) {
	f := svcNewRuntimeFixture(t)
	s := f.service(t)
	source := fstest.MapFS{"main.go": &fstest.MapFile{Data: []byte(svcAgentBackendMain)}}
	host := svcNewBackendHost(t, svcBackendSource{source}, backendhost.Options{AgentTurns: streamFactory{streamStub{s.AgentTurnsForInstance("build-monitor")}}})
	// This test includes a cold SDK build, which can exceed a minute on QA.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	instance := api.Instance{ID: "build-monitor", ApplicationID: "build-monitor", Scope: "project", ProjectID: "project", AgentTurns: true}
	if _, err := host.Ensure(ctx, instance); err != nil {
		t.Fatal(err)
	}
	missing, err := host.Call(ctx, instance, api.Request{Method: "GET", Path: "read"})
	if err != nil || missing.Status != 404 {
		t.Fatalf("typed reverse RPC error: %+v %v", missing, err)
	}
	input := svcAgentInput("job")
	input.Overrides = &api.AgentOverrides{SystemPrompt: "custom", Tools: []api.AgentTool{{Name: "lookup"}}}
	payload, _ := json.Marshal(input)
	streamed, err := host.Call(ctx, instance, api.Request{Method: "POST", Path: "stream", Body: payload})
	if err != nil || streamed.Status != 200 || string(streamed.Body) != `"beforeafter done"` {
		t.Fatalf("stream: %+v %v", streamed, err)
	}
	input.Overrides = &api.AgentOverrides{}
	body, _ := json.Marshal(input)
	response, err := host.Call(ctx, instance, api.Request{Method: "POST", Path: "start", Body: body})
	if err != nil || response.Status != 200 {
		t.Fatalf("start: %+v %v", response, err)
	}
	if f.prompts.inputs[0].Overrides == nil {
		t.Fatal("empty override reverted to unrestricted defaults")
	}
	f.prompts.finish(0, runservice.RunResult{Output: "build checked"})
	svcEventually(t, func() bool {
		response, err := host.Call(ctx, instance, api.Request{Method: "GET", Path: "read"})
		var turn api.AgentTurn
		_ = json.Unmarshal(response.Body, &turn)
		return err == nil && turn.Status == "succeeded" && turn.Output == "build checked"
	})
	input.ChatID = "other"
	body, _ = json.Marshal(input)
	denied, err := host.Call(ctx, instance, api.Request{Method: "POST", Path: "start", Body: body})
	if err != nil || denied.Status != 403 {
		t.Fatalf("typed authorization rejection: %+v %v", denied, err)
	}
}

// svcScheduledBackendMain is the smallest background application that owns a
// durable, agent-created reminder: it stores the task, wakes on its own clock,
// starts one agent turn per task, and settles it only after the turn's receipt
// says it finished.
const svcScheduledBackendMain = `package main
import("encoding/json";"os";"path/filepath";"strings";"sync";"time";"github.com/futrx-com/remote.futrx.com/pkg/applications";"github.com/futrx-com/remote.futrx.com/pkg/applications/rpc")
type task struct{ID,ChatID,Owner,Prompt string;At time.Time;Archived bool;RunCount int}
type backend struct{turns applications.AgentTurns;mu sync.Mutex;file string;tasks map[string]task}
func main(){rpc.ServeWithRuntime(func(r applications.Runtime)applications.Backend{return &backend{turns:r.AgentTurns,tasks:map[string]task{}}})}
func(b *backend) Describe()(applications.Descriptor,error){return applications.Descriptor{APIVersion:applications.APIVersion},nil}
func(b *backend) Init(i applications.Instance)error{
 b.file=filepath.Join(i.DataDir,"tasks.json");if err:=os.MkdirAll(i.DataDir,0o700);err!=nil{return err}
 if data,err:=os.ReadFile(b.file);err==nil{if err:=json.Unmarshal(data,&b.tasks);err!=nil{return err}}
 go func(){for range time.Tick(100*time.Millisecond){b.tick()}}();return nil}
func(b *backend) save()error{data,_:=json.Marshal(b.tasks);return os.WriteFile(b.file,data,0o600)}
func(b *backend) tick(){
 b.mu.Lock();due:=[]task{};for _,t:=range b.tasks{if !t.Archived&&!time.Now().Before(t.At){due=append(due,t)}};b.mu.Unlock()
 for _,t:=range due{
  turn,err:=b.turns.Start(applications.AgentTurnRequest{RequestID:t.ID,ChatID:t.ChatID,OwnerEmail:t.Owner,Prompt:t.Prompt})
  if err!=nil||turn.Status!="succeeded"{continue}
  b.mu.Lock();t.Archived=true;t.RunCount++;b.tasks[t.ID]=t;err=b.save();b.mu.Unlock()
  if err==nil{_=b.turns.Forget(t.ID)}}}
func(b *backend) Handle(r applications.Request)(applications.Response,error){
 b.mu.Lock();defer b.mu.Unlock()
 if r.Method=="POST"&&r.Path=="tasks"&&r.Agent!=nil{
  var in struct{Prompt string;At time.Time};if err:=json.Unmarshal(r.Body,&in);err!=nil{return applications.JSON(400,"bad task"),nil}
  t:=task{ID:"reminder",ChatID:r.Agent.ChatID,Owner:r.Caller.Email,Prompt:in.Prompt,At:in.At};b.tasks[t.ID]=t
  if err:=b.save();err!=nil{return applications.Response{},err};return applications.JSON(201,t),nil}
 if t,ok:=b.tasks[strings.TrimPrefix(r.Path,"tasks/")];ok&&r.Method=="GET"{return applications.JSON(200,t),nil}
 return applications.JSON(404,"missing"),nil}`

func TestBackgroundApplicationOwnsDeliveryAcrossChildRestart(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	const id = applications.ScheduledTasksID
	// Match the Marketplace entry and exercise dispatch from a child process.
	catalog := svcSourceCatalog{
		application: service.Application{
			ID: id, Name: "Scheduled Tasks", Description: "Runtime fixture", Version: "1",
			Source: applications.SourceUploaded,
			Scopes: []applications.Scope{applications.ScopeProject},
			Backend: &service.ApplicationBackend{
				Access: applications.BackendAccessRegistered, Background: true, AgentTurns: true, AgentTools: true,
			},
		},
		source: fstest.MapFS{"main.go": &fstest.MapFile{Data: []byte(svcScheduledBackendMain)}},
	}
	f := svcNewRuntimeFixture(t)
	f.store.byProject = map[string][]applications.Instance{"project": {{ID: "scheduler", ApplicationID: id, Scope: applications.ScopeProject, ProjectID: "project", Status: applications.StatusRunning}}}
	events := coreevents.NewApplicationBus(ctx)
	defer events.Close()
	host := svcNewBackendHost(t, catalog, backendhost.Options{Events: events})
	deps := f.dependencies()
	deps.Prompts = &svcRuntimePrompts{}
	deps.ProjectPrompts = f.prompts
	s := service.New(catalog, f.store, nil, nil, nil, service.WithBackendHost(host), service.WithAgentRuntime(ctx, deps), service.WithAgentToolURL("https://remote.test"))
	defer s.Close()
	host.SetAgentTurns(s)
	s.RestoreBackground(ctx)
	access, err := s.IssueApplicationTools(ctx, runservice.ApplicationToolRequest{Actor: runservice.Actor{Email: "owner@example.com"}, ChatID: "chat", ProjectID: "project"})
	if err != nil {
		t.Fatal(err)
	}
	defer access.Revoke()
	body, _ := json.Marshal(map[string]any{"prompt": "Check build_123", "chatId": "forged", "at": time.Now().Add(3 * time.Second).UTC().Format(time.RFC3339Nano)})
	response, err := s.CallAgentApplication(ctx, access.Env["REMOTE_APPLICATION_GRANT"], id, api.Request{Method: "POST", Path: "tasks", Body: body})
	if err != nil || response.Status != 201 {
		t.Fatalf("create: %d %s %v", response.Status, response.Body, err)
	}
	var task struct{ ID, ChatID string }
	_ = json.Unmarshal(response.Body, &task)
	if task.ChatID != "chat" {
		t.Fatal("agent call was not bound to the granting chat")
	}
	// The task outlives its process: the restored child fires it on its own clock.
	if err := host.Stop(ctx, "scheduler"); err != nil {
		t.Fatal(err)
	}
	s.RestoreBackground(ctx)
	svcEventually(t, func() bool { return f.prompts.count() == 1 })
	f.prompts.mu.Lock()
	input := f.prompts.inputs[0]
	f.prompts.mu.Unlock()
	if input.ApplicationID != id || input.ApplicationRequestID == "" || input.ChatID != "chat" || input.Actor.Email != "owner@example.com" {
		t.Fatalf("origin: %+v", input)
	}
	// A child crash while Remote executes the turn must reconnect to its receipt.
	if err := host.Stop(ctx, "scheduler"); err != nil {
		t.Fatal(err)
	}
	s.RestoreBackground(ctx)
	f.prompts.finish(0, runservice.RunResult{Output: "reminder delivered"})
	svcEventually(t, func() bool {
		response, err := s.CallBackend(ctx, "scheduler", api.Request{Method: "GET", Path: "tasks/" + task.ID}, svcCaller("owner@example.com", false))
		var task struct {
			Archived bool
			RunCount int
		}
		_ = json.Unmarshal(response.Body, &task)
		return err == nil && task.Archived && task.RunCount == 1
	})
	if f.prompts.count() != 1 {
		t.Fatal("child restart duplicated accepted work")
	}
}
