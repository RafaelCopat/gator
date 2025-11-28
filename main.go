package main

import (
	"database/sql"
	"fmt"
	"os"

	_ "github.com/lib/pq"
	"github.com/rafaelcopat/gator/internal/config"
	"github.com/rafaelcopat/gator/internal/database"
)

func main() {
	configFile, err := config.ReadConfig()
	if err != nil {
		fmt.Printf("error: %v", err)
		os.Exit(1)
	}

	configFile, err = config.ReadConfig()
	if err != nil {
		fmt.Printf("error: %v", err)
		os.Exit(1)
	}

	var st config.State
	st.Cfg = &configFile

	db, err := sql.Open("postgres", st.Cfg.DbURL)
	if err != nil {
		fmt.Printf("error: %v", err)
		os.Exit(1)
	}

	dbQueries := database.New(db)
	st.Db = dbQueries

	var cmds config.Commands
	cmds.Cmds = make(map[string]func(*config.State, config.Command) error)
	cmds.Register("login", config.HandlerLogin)
	cmds.Register("register", config.HandlerRegister)
	cmds.Register("reset", config.HandlerReset)
	cmds.Register("users", config.HandlerUsers)
	cmds.Register("agg", config.HandleAgg)
	cmds.Register("feeds", config.HandleFeeds)

	cmds.Register("addfeed", config.MiddlewareLoggedIn(config.HandleAddFeed))
	cmds.Register("follow", config.MiddlewareLoggedIn(config.HandleFollow))
	cmds.Register("following", config.MiddlewareLoggedIn(config.HandleFollowing))
	cmds.Register("unfollow", config.MiddlewareLoggedIn(config.HandlerUnfollow))

	if len(os.Args) < 2 {
		fmt.Println("command error ")
		os.Exit(1)
	}

	arg1 := os.Args[1]
	var arg2 string
	if len(os.Args) > 2 {
		arg2 = os.Args[2]
	} else {
		arg2 = ""
	}

	var arg3 string
	if len(os.Args) > 3 {
		arg3 = os.Args[3]
	} else {
		arg3 = ""
	}

	cmd := config.Command{
		Name: arg1,
		Args: []string{arg2, arg3},
	}

	err = cmds.Run(&st, cmd)
	if err != nil {
		fmt.Printf("error: %v", err)
		os.Exit(1)
	}
}
