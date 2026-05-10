package server

import (
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/c-m-hunt/pool-scorebug/server/api"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	log "github.com/sirupsen/logrus"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

type Message struct {
	Type string       `json:"type"`
	Data api.Scorebug `json:"data"`
}

var clients = make(map[*websocket.Conn]bool)
var broadcast = make(chan Message)

type Config struct {
	buildPath string
	stateFile *string
}

func NewConfig(buildPath string, stateFile *string) Config {
	return Config{
		buildPath: buildPath,
		stateFile: stateFile,
	}
}

func Start(config Config) {
	api.LoadState(config.stateFile)
	r := gin.Default()
	r.Use(cors.New(cors.Config{
		AllowAllOrigins: true,
		AllowMethods:    []string{"GET", "POST"},
		AllowHeaders:    []string{"Origin", "Content-Type"},
		ExposeHeaders:   []string{"Content-Length"},
		MaxAge:          12 * time.Hour,
	}))

	// Static routes
	r.Static("/admin", "../client/build")
	r.Static("/scorebug", "../client/build")
	r.Static("/scoreboard", "../client/build")
	r.Static("/sidebar", "../client/build")
	r.Static("/static", "../client/build/static")
	r.GET("/match", api.GetScorebug)
	r.POST("/match", func(ctx *gin.Context) {
		scorebug := api.SetScorebug(ctx)
		err := api.SaveState(config.stateFile, *scorebug)
		if err != nil {
			log.Error(err)
		}
		if scorebug != nil {
			broadcast <- Message{
				Type: "scorebug",
				Data: *scorebug,
			}
		} else {
			return
		}
	})
	r.POST("/match/:liveGame", api.SetLiveGame)
	r.GET("/reset", api.ResetState)

	// Websocket routes
	r.GET("/ws", handleConnections)
	go handleMessages()

	// Get network IP
	err, ip := getNetworkIp()
	if err != nil {
		log.Error(err)
	}
	log.Info(fmt.Sprintf("Server started on http://%s:8080/admin", ip))
	// Start server
	r.Run()
}

func handleConnections(ctx *gin.Context) {
	// func handleConnections(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(ctx.Writer, ctx.Request, nil)
	if err != nil {
		fmt.Println(err)
		return
	}
	defer conn.Close()

	clients[conn] = true

	for {
		var msg Message
		err := conn.ReadJSON(&msg)
		if err != nil {
			fmt.Println(err)
			delete(clients, conn)
			return
		}

		broadcast <- msg
	}
}

func handleMessages() {
	for {
		msg := <-broadcast

		for client := range clients {
			err := client.WriteJSON(msg)
			if err != nil {
				fmt.Println(err)
				client.Close()
				delete(clients, client)
			}
		}
	}
}

func getNetworkIp() (error, string) {
    addrs, err := net.InterfaceAddrs()
    if err != nil {
        panic(err)
    }
    for _, addr := range addrs {
        ipNet, ok := addr.(*net.IPNet)
        if ok && !ipNet.IP.IsLoopback() && ipNet.IP.To4() != nil {
			return nil, ipNet.IP.String()
        }
    }
	return nil, ""
}