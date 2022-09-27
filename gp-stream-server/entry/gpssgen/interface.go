//go:build ignore
// +build ignore

package main

import (
	"fmt"
	"os"
	"strings"
	"text/template"

	"github.com/spf13/cobra"
)

const interfaceTmpl = `{{if Create }}package gpss

import "context"{{end}}
{{define "FixMe"}}needs comments.{{end}}{{define "TypeDefine"}}type {{.}} struct {}{{end}}
{{range .Func}}{{with $f := Req . }}// {{$f}} {{template "FixMe"}}
{{template "TypeDefine" $f}}
{{end}}
{{with $f := Rsp . }}// {{$f}} {{template "FixMe"}}
{{template "TypeDefine" $f}}
{{end}}
{{end}}// {{.Name}}Service is a {{.Name}} service
type {{.Name}}Service interface {
{{range .Func}}	{{with $f := title . }}// {{$f}} {{template "FixMe"}}
	{{$f}}(ctx context.Context, req *{{$f}}Request) (rsp *{{$f}}Response, err error){{end}}
{{end}}}
`

var fileName string

// service is an interface with its functions
type service struct {
	Name string
	Func []string
}

// rootCmd represents the base command when called without any subcommands
var rootCmd = &cobra.Command{
	Use:   "gpssgen",
	Short: "auto generate codes for gpss project",
}

var interfaceCmd = &cobra.Command{
	Use:   "interface <interfaceName> <functionName ...>",
	Short: "generate interface and its functions",
	Long: `
This command will generate codes of interface and its functions with parameters.
The final interface name will append a 'Service' suffix.
Every function will have two arguments, the first argument is always the context.Context,
and the second is FuncRequest; and will return a FuncResponse with an error.
Each exported functions/varibales/types will have a comment which is needed to complete by yourself.
`,
	Example: `
"gpssgen i user create get" will generate codes as below:

	type CreateRequest struct {}
	// ...
	type GetResponse struct {}

	// UserService is a user service
	type UserService struct {
		Create(ctx context.Context, req *CreateRequest) (rsp *CreateResponse, err error)
		Get(ctx context.Context, req *GetRequest) (rsp *GetResponse, err error)
	}`,
	Aliases: []string{"i"},
	Run: func(cmd *cobra.Command, args []string) {
		if len(args) < 2 {
			cmd.Usage()
			return
		}
		name, funs := args[0], args[1:]
		if len(funs) == 0 {
			cmd.Usage()
			return
		}
		funcFactory := func(surfix string) func(input string) string {
			f := func(input string) string {
				return strings.Title(input) + surfix
			}
			return f
		}
		funcReq := funcFactory("Request")
		funcRsp := funcFactory("Response")
		serviceName := strings.Title(name)
		s := &service{Name: serviceName, Func: funs}
		var fname string
		if "" != fileName {
			fname = fileName
		} else {
			fname = strings.ToLower(serviceName) + ".go"
		}

		var isCreate bool
		_, err := os.Stat(fname)
		isCreate = os.IsNotExist(err)
		funcIsCreate := func() bool {
			return isCreate
		}

		funcMap := template.FuncMap{
			"title":  strings.Title,
			"Req":    funcReq,
			"Rsp":    funcRsp,
			"Create": funcIsCreate,
		}

		t, err := template.New("services").Funcs(funcMap).Parse(interfaceTmpl)
		if err != nil {
			fmt.Printf("parse fail: %v\n", err)
			return
		}
		file, err := os.OpenFile(fname, os.O_CREATE|os.O_APPEND|os.O_RDWR, 0644)
		defer file.Close()
		if err != nil {
			fmt.Printf("create file fail: %v\n", err)
			return
		}
		err = t.Execute(file, s)
		if err != nil {
			fmt.Printf("parse fail: %v\n", err)
		}
	},
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.AddCommand(interfaceCmd)
	interfaceCmd.PersistentFlags().StringVarP(&fileName, "file", "f", "", "generate to file, default is the yourInterfaceName.go")
}
