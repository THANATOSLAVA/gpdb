package controller

import (
	"bytes"
	"database/sql"
	"fmt"
	"log"
	"net"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"golang.org/x/net/context"

	"github.com/golang/protobuf/proto"
	protobuf "github.com/golang/protobuf/ptypes/empty"
	"github.com/greenplum-db/gpss/api"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

var GpssPrefix = "gpss"
var GpfdistAddress = ""

type server struct{}

// S is a grpc server structure.
var S = &server{}

func before(ctx context.Context,
	req interface{},
	info *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler) (resp interface{}, err error) {
	log.Println(info.FullMethod, req)
	return handler(ctx, req)
}

// Run
func Run(grpcaddr string) {
	/* create socket */
	lis, err := net.Listen("tcp", grpcaddr)
	if err != nil {
		log.Fatalf("Failed to Listen port %v : %v", grpcaddr, err.Error())
	}

	/* init grpc server */
	ser := grpc.NewServer(grpc.UnaryInterceptor(before))
	api.RegisterGpssServer(ser, S)

	reflection.Register(ser)

	/* sanity check */
	if err := ser.Serve(lis); err != nil {
		log.Fatalf("Failed to serve: %v", err)
	}
}

func buildConnString(in *api.ConnectRequest) string {
	var opts bytes.Buffer

	if len(in.GetHost()) > 0 {
		opts.WriteString(fmt.Sprintf("host=%s ", in.GetHost()))
	}

	if in.GetPort() > 0 {
		opts.WriteString(fmt.Sprintf("port=%v ", in.GetPort()))
	}

	if len(in.GetUsername()) > 0 {
		opts.WriteString(fmt.Sprintf("user=%s ", in.GetUsername()))
	}

	if len(in.GetPassword()) > 0 {
		opts.WriteString(fmt.Sprintf("password=%s ", in.GetPassword()))
	}

	if len(in.GetDB()) > 0 {
		opts.WriteString(fmt.Sprintf("dbname=%s ", in.GetDB()))
	} else {
		log.Println("Notice: no database provided, use username as database")
	}

	if in.GetUseSSL() {
		opts.WriteString(fmt.Sprintf("sslmode=verify-full"))
	} else {
		opts.WriteString(fmt.Sprintf("sslmode=disable"))
	}

	return opts.String()
}

// Open establishes a connection to GreenplumDB cluster,
// and returns Session object.
func (s *server) Connect(ctx context.Context, request *api.ConnectRequest) (*api.Session, error) {
	log.Println("Connect: ", request)
	opt := buildConnString(request)
	sessid, err := GetSessionManager().NewSession(opt)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &api.Session{ID: sessid}, nil
}

// Close frees all resources allocated for a session.
func (s *server) Disconnect(ctx context.Context, session *api.Session) (*protobuf.Empty, error) {
	log.Println("Disconnect: ", session)
	err := GetSessionManager().DelSession(session.ID)
	if err != nil {
		err = status.Error(codes.Internal, err.Error())
	}
	return &protobuf.Empty{}, err
}

func getSessionByID(requestSession *api.Session) (*Session, error) {
	if requestSession == nil {
		return nil, status.Error(codes.InvalidArgument, "Empty session")
	}

	session, ok := GetSessionManager().GetSession(requestSession.ID)
	if !ok {
		return nil, status.Error(codes.Internal, fmt.Sprintf("session not exists,sessionID:%s", requestSession.ID))
	}

	return session, nil
}

func execInsert(table, extTable string, session *Session) {
	defer session.QueryGroup.Done()
	query := "INSERT INTO " + table + " SELECT * FROM " + extTable + ";"
	_, err := session.DB.Exec(query)
	log.Println("execInsert: ", err)

	session.StatusChannel <- err

}

// Prepare prepares Session for read or write operation.
func (s *server) Open(ctx context.Context, request *api.OpenRequest) (*protobuf.Empty, error) {
	log.Println("Open: ", request)
	session, err := getSessionByID(request.Session)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	// Ensure there's only one query is running for each session
	if !session.Prepare() {
		return nil, status.Error(codes.Internal, "Session is already opened")
	}

	ok, err := checkTableName(request.TableName, session.DB)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !ok {
		return nil, status.Error(codes.InvalidArgument, "Table not found: "+request.TableName)
	}

	extTableName := request.TableName + "_w_ext"

	ok, err = checkTableName(extTableName, session.DB)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	//TODO:: we can hash the extTableName to hidden the details in future
	channelpattern := extTableName

	if !ok {
		_, err := session.DB.Exec(`CREATE EXTERNAL TABLE ` + extTableName + `(LIKE ` + request.TableName + `)
		LOCATION('gpfdist://` + GpfdistAddress + "/" + GpssPrefix + "/" + channelpattern + `')
		FORMAT 'CUSTOM' (formatter = 'protobuf_in');
		`)
		if err != nil {
			return nil, status.Error(codes.Internal, err.Error())
		}
	}

	GetSessionManager().RegisterChannel(channelpattern, session.DataChannel)
	asyncExecInsert(request.TableName, extTableName, session)
	return &protobuf.Empty{}, nil
}
func asyncExecInsert(table, extTable string, session *Session) {
	session.QueryGroup.Add(1)
	go execInsert(table, extTable, session)
}

func (s *server) Write(ctx context.Context, request *api.WriteRequest) (*protobuf.Empty, error) {
	log.Println("Write: ", request)
	session, err := getSessionByID(request.Session)
	if err != nil {
		e := status.Error(codes.InvalidArgument, err.Error())
		return nil, e
	}

	// Start a goroutine to write data to dataChannel
	session.DataGroup.Add(1)
	go func(session *Session, rows []*api.Row) {
		defer session.DataGroup.Done()
		for _, row := range rows {
			data, err := proto.Marshal(row)
			if err != nil {
				session.StatusChannel <- err
				return
			}
			log.Println("send to datachannel : ", data)
			session.DataChannel <- data
		}
		session.StatusChannel <- nil

	}(session, request.Data)

	err = <-session.StatusChannel
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &protobuf.Empty{}, nil
}

func (s *server) Close(ctx context.Context, request *api.CloseRequest) (*protobuf.Empty, error) {
	log.Println("Close: ", request)
	session, err := getSessionByID(request.Session)
	if err != nil {
		e := status.Error(codes.InvalidArgument, err.Error())
		return nil, e
	}

	err = session.Finish()
	if err != nil {
		return nil, err
	}
	return &protobuf.Empty{}, nil
}

// ListSchema lists all available schemas in a database
func (s *server) ListSchema(ctx context.Context, request *api.ListSchemaRequest) (*api.Schemas, error) {
	log.Println("ListSchema: ", request)
	session, err := getSessionByID(request.Session)
	if err != nil {
		return nil, err
	}

	sql := `
		SELECT n.nspname AS "Name",
		pg_catalog.pg_get_userbyid(n.nspowner) AS "Owner"
		FROM pg_catalog.pg_namespace n
		WHERE	(n.nspname !~ '^pg_temp_' OR
				n.nspname = (pg_catalog.current_schemas(true))[1])
		ORDER BY 1;
	`
	rows, err := session.DB.Query(sql)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	defer rows.Close()

	schemas := api.Schemas{}
	for rows.Next() {
		var schema api.Schema
		if err := rows.Scan(&schema.Name, &schema.Owner); err != nil {
			return nil, status.Error(codes.Internal, err.Error())
		}
		schemas.Schemas = append(schemas.Schemas, &schema)
	}
	if err := rows.Err(); err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &schemas, nil
}

// ListTable lists all tables and views in a schema
func (s *server) ListTable(ctx context.Context, request *api.ListTableRequest) (*api.Tables, error) {
	log.Println("ListTable: ", request)
	session, err := getSessionByID(request.Session)
	if err != nil {
		return nil, err
	}

	if request.Schema == "" {
		request.Schema = "public"
	}

	sql := `
		SELECT c.relname as "Name",
		CASE c.relkind 
			WHEN 'r' THEN 'table' 
			WHEN 'v' THEN 'view' 
			WHEN 'i' THEN 'index' 
			WHEN 'S' THEN 'sequence' 
			WHEN 's' THEN 'special' 
		END as "Type"
		FROM pg_catalog.pg_class c
		LEFT JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE c.relkind IN ('r','v','S','')
			AND c.relstorage IN ('h', 'a', 'c','x','v','')
			AND n.nspname = $1;
	`
	rows, err := session.DB.Query(sql, request.Schema)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	defer rows.Close()

	tables := api.Tables{}
	for rows.Next() {
		var table api.TableInfo
		var tabletype string
		if err := rows.Scan(&table.Name, &tabletype); err != nil {
			return nil, status.Error(codes.Internal, err.Error())
		}
		switch tabletype {
		case "table":
			table.Type = api.RelationType_Table
		case "view":
			table.Type = api.RelationType_View
		case "index":
			table.Type = api.RelationType_Index
		case "sequence":
			table.Type = api.RelationType_Sequence
		case "special":
			table.Type = api.RelationType_Special
		default:
			table.Type = api.RelationType_Other
		}
		tables.Tables = append(tables.Tables, &table)
	}
	if err := rows.Err(); err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &tables, nil
}

func checkTableName(name string, db *sql.DB) (bool, error) {
	if len(name) == 0 {
		return false, fmt.Errorf("TableName is required")
	}

	parts := strings.Split(name, ".")
	if len(parts) != 2 {
		return false, fmt.Errorf("TableName should in the form of Schema.Table")
	}
	schema := parts[0]
	table := parts[1]

	sql := `SELECT c.oid
	FROM pg_catalog.pg_class c
	LEFT JOIN pg_catalog.pg_namespace n 
	ON n.oid = c.relnamespace
	WHERE c.relname = $1
	AND n.nspname = $2
	`

	rs, err := db.Query(sql, table, schema)
	if err != nil {
		return false, err
	}
	defer rs.Close()
	return rs.Next(), nil
}

// DescribeTable decribes table metadata(column name and column type)
func (s *server) DescribeTable(ctx context.Context, request *api.DescribeTableRequest) (*api.Columns, error) {
	log.Println("DescribeTable: ", request)
	session, err := getSessionByID(request.Session)
	if err != nil {
		return nil, err
	}

	ok, err := checkTableName(request.TableName, session.DB)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !ok {
		return nil, status.Error(codes.InvalidArgument, "Table not found: "+request.TableName)
	}

	rows, err := session.DB.Query("SELECT * FROM " + request.TableName + " LIMIT 0;")
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	defer rows.Close()

	var columns api.Columns
	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	for _, column := range types {
		precision, scale, hasPrecisionScale := column.DecimalSize()
		length, hasLength := column.Length()
		nullable, hasNull := column.Nullable()
		columns.Columns = append(columns.Columns, &api.ColumnInfo{
			Name:              column.Name(),
			HasLength:         hasLength,
			Length:            length,
			HasPrecisionScale: hasPrecisionScale,
			Precision:         precision,
			Scale:             scale,
			DatabaseType:      column.DatabaseTypeName(),
			HasNullable:       hasNull,
			Nullable:          nullable,
		})
	}

	if err := rows.Err(); err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &columns, nil
}
