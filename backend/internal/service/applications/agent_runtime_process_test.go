package applications_test

import (
	"context"
	"encoding/json"
	"io/fs"
	"testing"
	"testing/fstest"
	"time"

	coreevents "github.com/futrx-com/remote.futrx.com/internal/core/events"
	runservice "github.com/futrx-com/remote.futrx.com/internal/features/run/service"
	hostapps "github.com/futrx-com/remote.futrx.com/internal/integration/applications"
	catalogapps "github.com/futrx-com/remote.futrx.com/internal/integration/containers/applications"
	svc "github.com/futrx-com/remote.futrx.com/internal/service/applications"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

type agentBackendSource struct{ source fs.FS }

func (c agentBackendSource) BackendSource(string) (fs.FS, bool) { return c.source, true }

const agentBackendMain = `package main
import("encoding/json";"errors";"github.com/futrx-com/remote.futrx.com/pkg/applications";"github.com/futrx-com/remote.futrx.com/pkg/applications/rpc")
type backend struct{turns applications.AgentTurns}
func main(){rpc.ServeWithRuntime(func(r applications.Runtime)applications.Backend{return &backend{turns:r.AgentTurns}})}
func(b *backend) Describe()(applications.Descriptor,error){return applications.Descriptor{APIVersion:applications.APIVersion},nil}
func(b *backend) Init(applications.Instance)error{return nil}
func(b *backend) Handle(r applications.Request)(applications.Response,error){
 if r.Path=="read"{turn,err:=b.turns.Read(applications.AgentTurnQuery{RequestID:"job"});if errors.Is(err,applications.ErrAgentTurnNotFound){return applications.JSON(404,"missing"),nil};if err!=nil{return applications.Response{},err};return applications.JSON(200,turn),nil}
 var request applications.AgentTurnRequest;if err:=json.Unmarshal(r.Body,&request);err!=nil{return applications.Response{},err}
 turn,err:=b.turns.Start(request);if errors.Is(err,applications.ErrAgentAccess){return applications.JSON(403,"denied"),nil};if err!=nil{return applications.Response{},err};return applications.JSON(200,turn),nil
}`

func TestIndependentApplicationStartsAndReadsThroughGeneratedSDK(t *testing.T) {
	f := newRuntimeFixture(t)
	s := f.service(t)
	source := fstest.MapFS{"main.go": &fstest.MapFile{Data: []byte(agentBackendMain)}}
	host := hostapps.New(t.TempDir(), agentBackendSource{source}, hostapps.Options{AgentTurns: s})
	defer host.Shutdown()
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
	input := agentInput("job")
	body, _ := json.Marshal(input)
	response, err := host.Call(ctx, instance, api.Request{Method: "POST", Path: "start", Body: body})
	if err != nil || response.Status != 200 {
		t.Fatalf("start: %+v %v", response, err)
	}
	f.prompts.finish(0, runservice.RunResult{Output: "build checked"})
	eventually(t, func() bool {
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

// scheduledBackendMain is the smallest background application that owns a
// durable, agent-created reminder: it stores the task, wakes on its own clock,
// starts one agent turn per task, and settles it only after the turn's receipt
// says it finished.
const scheduledBackendMain = `package main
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
	const id = "reminders"
	manifest := `{"id":"reminders","name":"Reminders","description":"Runtime fixture","version":"1","scopes":["project"],` +
		`"backend":{"access":"registered","background":true,"agentTurns":true,"agentTools":true}}`
	registry, err := catalogapps.NewRegistry(fstest.MapFS{
		"applications/" + id + "/application.json": &fstest.MapFile{Data: []byte(manifest)},
		"applications/" + id + "/backend/main.go":  &fstest.MapFile{Data: []byte(scheduledBackendMain)},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	f := newRuntimeFixture(t)
	f.store.instances = map[string]svc.Instance{"scheduler": {ID: "scheduler", ApplicationID: id, Scope: svc.ScopeProject, ProjectID: "project", Status: svc.StatusRunning}}
	events := coreevents.NewApplicationBus(ctx)
	defer events.Close()
	host := hostapps.New(t.TempDir(), registry, hostapps.Options{Events: events})
	defer host.Shutdown()
	s := svc.New(registry, f.store, nil, nil, nil, svc.WithBackendHost(host), svc.WithAgentRuntime(ctx, svc.AgentDependencies{Chats: runtimeChats{}, Projects: f.access, Identities: f.access, Prompts: f.prompts, Turns: f.repo}), svc.WithAgentToolURL("https://remote.test"))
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
	eventually(t, func() bool { return f.prompts.count() == 1 })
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
	eventually(t, func() bool {
		response, err := s.CallBackend(ctx, "scheduler", api.Request{Method: "GET", Path: "tasks/" + task.ID}, api.Caller{Email: "owner@example.com"})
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
