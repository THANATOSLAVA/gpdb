package main

import (
	"context"
	"fmt"
	"log"

	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"google.golang.org/grpc"
)

var configFile string
var blockSize = 1000
var gpssHost = "localhost"
var gpssPort = 5000

func main() {
	// submit a job
	addr := fmt.Sprintf("%v:%v", gpssHost, gpssPort)
	conn, err := grpc.Dial(addr, grpc.WithInsecure())
	client := api.NewGpkafkaClient(conn)
	req := &api.Job{}
	job, err := client.SubmitJob(context.Background(), req)
	handleError("", err)
	log.Printf("Successfully submit the job,the job ID is %v.\n", job.ID)

	//remove a job
	empty, err := client.RemoveJob(context.Background(), job)
	handleError("", err)
	if err == nil {
		log.Printf("Successfully remove the job %v\n", empty)
	}

}

func handleError(msg string, err error) {
	if err != nil {
		log.Println(msg)
		log.Fatal(err)
	}
}
