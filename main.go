package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"

	dtapi "github.com/dapr/durabletask-go/api"
	dtclient "github.com/dapr/durabletask-go/client"
	"github.com/dapr/durabletask-go/task"
)

type lg struct{}

func (lg) Debug(v ...any)            {}
func (lg) Debugf(f string, v ...any) {}
func (lg) Info(v ...any)             { log.Println(v...) }
func (lg) Infof(f string, v ...any)  { log.Printf(f, v...) }
func (lg) Warn(v ...any)             { log.Println(v...) }
func (lg) Warnf(f string, v ...any)  { log.Printf(f, v...) }
func (lg) Error(v ...any)            { log.Println(v...) }
func (lg) Errorf(f string, v ...any) { log.Printf(f, v...) }

var (
	httpEP = strings.TrimRight(os.Getenv("DAPR_HTTP_ENDPOINT"), "/")
	token  = os.Getenv("DAPR_API_TOKEN")
	appID  = getenv("APP_ID", "wallet")
)

func getenv(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func call(method, path string, body any) (int, string) {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, httpEP+path, rd)
	req.Header.Set("dapr-api-token", token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err.Error()
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func main() {
	// App server: hosts the LedgerActor type.
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {})
	mux.HandleFunc("/dapr/config", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"entities":["LedgerActor"]}`))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("{}")) })
	go http.ListenAndServe(":"+getenv("APP_PORT", "8080"), mux)
	time.Sleep(15 * time.Second) // let the tunnel + actor registration settle

	// 1. user actor state write+read (bound -> wallet-transactions)
	fmt.Println("== actor state ==")
	st, b := call("POST", "/v1.0/actors/LedgerActor/a1/method/Add", map[string]any{})
	fmt.Println("activate:", st, b)
	st, b = call("POST", "/v1.0/actors/LedgerActor/a1/state", []map[string]any{
		{"operation": "upsert", "request": map[string]any{"key": "k1", "value": "ledger-entry"}}})
	fmt.Println("write:", st, b)
	st, b = call("GET", "/v1.0/actors/LedgerActor/a1/state/k1", nil)
	fmt.Println("read :", st, b)

	// 2. workflow in the same app id
	fmt.Println("== workflow ==")
	u, _ := url.Parse(getenv("DAPR_GRPC_ENDPOINT", ""))
	host := u.Host
	conn, err := grpc.NewClient(host,
		grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{})),
		grpc.WithUnaryInterceptor(func(ctx context.Context, m string, req, rep any, cc *grpc.ClientConn, inv grpc.UnaryInvoker, o ...grpc.CallOption) error {
			return inv(metadata.AppendToOutgoingContext(ctx, "dapr-api-token", token), m, req, rep, cc, o...)
		}),
		grpc.WithStreamInterceptor(func(ctx context.Context, d *grpc.StreamDesc, cc *grpc.ClientConn, m string, s grpc.Streamer, o ...grpc.CallOption) (grpc.ClientStream, error) {
			return s(metadata.AppendToOutgoingContext(ctx, "dapr-api-token", token), d, cc, m, o...)
		}))
	if err != nil {
		log.Fatal(err)
	}
	reg := task.NewTaskRegistry()
	reg.AddActivityN("SayHello", func(c task.ActivityContext) (any, error) {
		var n string
		c.GetInput(&n)
		return "Hello, " + n + "!", nil
	})
	reg.AddWorkflowN("SingleActivity", func(c *task.WorkflowContext) (any, error) {
		var in string
		c.GetInput(&in)
		var out string
		err := c.CallActivity("SayHello", task.WithActivityInput(in)).Await(&out)
		return out, err
	})
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	cl := dtclient.NewTaskHubGrpcClient(conn, lg{})
	if err := cl.StartWorkItemListener(ctx, reg); err != nil {
		fmt.Println("workflow FAILED:", err)
		os.Exit(0)
	}
	id, err := cl.ScheduleNewWorkflow(ctx, "SingleActivity", dtapi.WithInput("Dapr"))
	if err != nil {
		fmt.Println("workflow FAILED:", err)
		os.Exit(0)
	}
	meta, err := cl.WaitForWorkflowCompletion(ctx, id, dtapi.WithFetchPayloads(true))
	if err != nil {
		fmt.Println("workflow FAILED:", err)
		os.Exit(0)
	}
	fmt.Println("workflow", id, "complete:", dtapi.WorkflowMetadataIsComplete(meta), "output:", meta.GetOutput().GetValue())

	os.Exit(0)
}
