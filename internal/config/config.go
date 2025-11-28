package config

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	"github.com/rafaelcopat/gator/internal/database"
)

type RSSFeed struct {
	Channel struct {
		Title       string    `xml:"title"`
		Link        string    `xml:"link"`
		Description string    `xml:"description"`
		Item        []RSSItem `xml:"item"`
	} `xml:"channel"`
}

type RSSItem struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	Description string `xml:"description"`
	PubDate     string `xml:"pubDate"`
}

type State struct {
	Cfg *Config
	Db  *database.Queries
}

type Command struct {
	Name string
	Args []string
}

type Commands struct {
	Cmds map[string]func(*State, Command) error
}

func (c *Commands) Run(s *State, cmd Command) error {
	f, ok := c.Cmds[cmd.Name]
	if !ok {
		return fmt.Errorf("unknown command: %s", cmd.Name)
	}

	return f(s, cmd)
}

func MiddlewareLoggedIn(
	handler func(s *State, cmd Command, user database.User) error,
) func(*State, Command) error {

	return func(s *State, cmd Command) error {

		if s.Cfg.CurrentUserName == "" {
			return errors.New("no current user, please login first")
		}

		user, err := s.Db.GetUser(context.Background(), s.Cfg.CurrentUserName)
		if err != nil {
			return fmt.Errorf("could not load current user: %w", err)
		}

		return handler(s, cmd, user)
	}
}

func (c *Commands) Register(name string, f func(*State, Command) error) {
	c.Cmds[name] = f
}

type Config struct {
	DbURL           string `json:"db_url"`
	CurrentUserName string `json:"current_user_name"`
}

func HandlerLogin(s *State, cmd Command) error {
	if len(cmd.Args) == 0 {
		return errors.New("username required")
	}

	_, err := s.Db.GetUser(context.Background(), cmd.Args[0])
	if err != nil {
		return errors.New("euser does not exist")
	}

	ok := s.Cfg.SetUser(cmd.Args[0])
	if ok != nil {
		return errors.New("error setting user")
	}

	fmt.Printf("User %s has been set.\n", cmd.Args[0])
	return nil
}

func HandlerRegister(s *State, cmd Command) error {
	if len(cmd.Args) == 0 {
		return errors.New("username required")
	}
	userParams := database.CreateUserParams{
		Name:      cmd.Args[0],
		ID:        uuid.New(),
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	user, err := s.Db.CreateUser(context.Background(), userParams)
	if err != nil {
		return fmt.Errorf("could not create user, %v", err)
	}

	s.Cfg.CurrentUserName = user.Name
	PrintUser(user)

	nCmd := Command{
		Name: "login",
		Args: []string{user.Name},
	}
	HandlerLogin(s, nCmd)
	return nil
}

func HandleAddFeed(s *State, cmd Command, user database.User) error {
	if len(cmd.Args) < 2 {
		return errors.New("usage: addfeed <name> <url>")
	}

	feedName := cmd.Args[0]
	feedURL := cmd.Args[1]

	if feedName == "" {
		return errors.New("invalid feed name")
	}

	if feedURL == "" {
		return errors.New("invalid feed url")
	}

	// 1. Ensure user is logged in
	if s.Cfg.CurrentUserName == "" {
		return errors.New("no current user, please login or register")
	}

	ctx := context.Background()

	now := time.Now().UTC()

	// 3. Create the feed
	feedParams := database.CreateFeedParams{
		ID:        uuid.New(),
		CreatedAt: now,
		UpdatedAt: now,
		Name:      feedName,
		Url:       feedURL,
		UserID:    user.ID,
	}

	feed, err := s.Db.CreateFeed(ctx, feedParams)
	if err != nil {
		return fmt.Errorf("could not create feed: %v", err)
	}

	PrintFeed(feed)

	// 4. Automatically create follow record
	followParams := database.CreateFeedFollowParams{
		ID:        uuid.New(),
		CreatedAt: now,
		UpdatedAt: now,
		UserID:    user.ID,
		FeedID:    feed.ID,
	}

	follow, err := s.Db.CreateFeedFollow(ctx, followParams)
	if err != nil {
		return fmt.Errorf("could not auto-follow feed: %v", err)
	}

	fmt.Printf("Automatically followed feed '%s' as user '%s'\n", follow.FeedName, follow.UserName)

	return nil
}

func HandlerReset(s *State, cmd Command) error {
	err := s.Db.ResetBase(context.Background())
	if err != nil {
		return fmt.Errorf("could not wipe database, %v", err)
	}
	return nil
}

func HandlerUsers(s *State, cmd Command) error {
	users, err := s.Db.GetUsers(context.Background())
	if err != nil {
		return fmt.Errorf("could not get users, %v", err)
	}
	for _, user := range users {
		print := fmt.Sprintf("* %s", user.Name)
		if user.Name == s.Cfg.CurrentUserName {
			print = print + " (current)"
		}
		fmt.Println(print)
	}
	return nil
}
func HandleAgg(s *State, cmd Command) error {
	rss, err := fetchFeed(context.Background(), "https://www.wagslane.dev/index.xml")
	if err != nil {
		return fmt.Errorf("could not fetch url, %v", err)
	}
	PrintRSS(rss)
	return nil
}

func configPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("failed to get HOME dir: %w", err)
	}
	return filepath.Join(home, ".gatorconfig.json"), nil
}

// Read reads ~/.gatorconfig.json and returns a Config struct.
func ReadConfig() (Config, error) {
	var cfg Config

	path, err := configPath()
	if err != nil {
		return cfg, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, fmt.Errorf("failed to read config file: %w", err)
	}

	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("failed to decode config: %w", err)
	}

	return cfg, nil
}

// SetUser updates CurrentUserName and writes the JSON file back to ~/.gatorconfig.json.
func (c *Config) SetUser(name string) error {
	c.CurrentUserName = name

	path, err := configPath()
	if err != nil {
		return err
	}

	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to encode config: %w", err)
	}

	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}

	return nil
}

func (c Config) Print() {
	fmt.Println("Config:")
	fmt.Println("  DbURL:", c.DbURL)
	fmt.Println("  CurrentUserName:", c.CurrentUserName)
}

func PrintUser(u database.User) {
	fmt.Printf("User:\n")
	fmt.Printf("  ID:        %s\n", u.ID)
	fmt.Printf("  Name:      %s\n", u.Name)
	fmt.Printf("  CreatedAt: %s\n", u.CreatedAt.Format(time.RFC3339))
	fmt.Printf("  UpdatedAt: %s\n", u.UpdatedAt.Format(time.RFC3339))
}

func fetchFeed(ctx context.Context, feedURL string) (*RSSFeed, error) {
	client := &http.Client{}

	req, err := http.NewRequest("GET", feedURL, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", "gator")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	bytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var rss RSSFeed
	err = xml.Unmarshal(bytes, &rss)
	if err != nil {
		return nil, err
	}
	rss.Channel.Title = html.UnescapeString(rss.Channel.Title)
	rss.Channel.Description = html.UnescapeString(rss.Channel.Description)

	for i := range rss.Channel.Item {
		rss.Channel.Item[i].Title = html.UnescapeString(rss.Channel.Item[i].Title)
		rss.Channel.Item[i].Description = html.UnescapeString(rss.Channel.Item[i].Description)
	}

	return &rss, nil
}

func PrintRSS(feed *RSSFeed) {
	fmt.Println("==== RSS FEED ====")
	fmt.Printf("Title:       %s\n", feed.Channel.Title)
	fmt.Printf("Link:        %s\n", feed.Channel.Link)
	fmt.Printf("Description: %s\n", feed.Channel.Description)
	fmt.Println()

	fmt.Println("==== ITEMS ====")
	for i, item := range feed.Channel.Item {
		fmt.Printf("\nItem #%d\n", i+1)
		fmt.Printf("  Title:       %s\n", item.Title)
		fmt.Printf("  Link:        %s\n", item.Link)
		fmt.Printf("  Description: %s\n", item.Description)
		fmt.Printf("  PubDate:     %s\n", item.PubDate)
	}
}

func PrintFeed(f database.Feed) {
	fmt.Println("Feed:")
	fmt.Printf("  ID:        %s\n", f.ID)
	fmt.Printf("  Name:      %s\n", f.Name)
	fmt.Printf("  URL:       %s\n", f.Url)
	fmt.Printf("  UserID:    %s\n", f.UserID)
	fmt.Printf("  CreatedAt: %s\n", f.CreatedAt.Format(time.RFC3339))
	fmt.Printf("  UpdatedAt: %s\n", f.UpdatedAt.Format(time.RFC3339))
}

func HandleFeeds(s *State, cmd Command) error {

	feeds, err := s.Db.ListFeeds(context.Background())
	if err != nil {
		return fmt.Errorf("could not list feeds: %v", err)
	}

	if len(feeds) == 0 {
		fmt.Println("No feeds found.")
		return nil
	}

	for _, f := range feeds {
		fmt.Println("Feed:")
		fmt.Printf("  Name:     %s\n", f.FeedName)
		fmt.Printf("  URL:      %s\n", f.Url)
		fmt.Printf("  Added by: %s\n", f.UserName)
		fmt.Println()
	}

	return nil
}

func HandleFollow(s *State, cmd Command, user database.User) error {
	if len(cmd.Args) == 0 {
		return fmt.Errorf("usage: follow <feed-url>")
	}

	feedURL := cmd.Args[0]
	ctx := context.Background()

	// 1. Verifica usuário logado
	if s.Cfg.CurrentUserName == "" {
		return errors.New("no current user, please login first")
	}

	// 2. Busca o usuário atual no DB
	user, err := s.Db.GetUser(ctx, s.Cfg.CurrentUserName)
	if err != nil {
		return fmt.Errorf("could not fetch current user: %w", err)
	}

	// 3. Busca o feed pelo URL
	feed, err := s.Db.GetFeedByURL(ctx, feedURL)
	if err != nil {
		return fmt.Errorf("feed not found: %w", err)
	}

	// 4. Prepara o follow
	params := database.CreateFeedFollowParams{
		ID:        uuid.New(),
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
		UserID:    user.ID,
		FeedID:    feed.ID,
	}

	// 5. Cria o follow
	follow, err := s.Db.CreateFeedFollow(ctx, params)
	if err != nil {
		return fmt.Errorf("could not create follow: %w", err)
	}

	// 6. Confirmação
	fmt.Printf("Followed feed '%s' as user '%s'\n", follow.FeedName, follow.UserName)

	return nil
}

func HandleFollowing(s *State, cmd Command, user database.User) error {
	ctx := context.Background()

	// 1. Verifica usuário logado
	if s.Cfg.CurrentUserName == "" {
		return errors.New("no current user, please login first")
	}

	// 3. Busca todos os follows do usuário
	follows, err := s.Db.GetFeedFollowsForUser(ctx, user.ID)
	if err != nil {
		return fmt.Errorf("could not load followed feeds: %w", err)
	}

	// 4. Se não segue ninguém
	if len(follows) == 0 {
		fmt.Println("You are not following any feeds.")
		return nil
	}

	// 5. Imprime os feeds seguidos
	fmt.Println("Following:")
	for _, f := range follows {
		fmt.Printf("  - %s\n", f.FeedName)
	}

	return nil
}

func HandlerUnfollow(s *State, cmd Command, user database.User) error {
	if len(cmd.Args) == 0 {
		return fmt.Errorf("usage: unfollow <feed-url>")
	}

	feedURL := cmd.Args[0]
	ctx := context.Background()

	// 1. Fetch feed by URL
	feed, err := s.Db.GetFeedByURL(ctx, feedURL)
	if err != nil {
		return fmt.Errorf("feed not found: %w", err)
	}

	// 2. Delete the follow record
	err = s.Db.DeleteFeedFollow(ctx, database.DeleteFeedFollowParams{
		UserID: user.ID,
		FeedID: feed.ID,
	})
	if err != nil {
		return fmt.Errorf("could not unfollow feed: %w", err)
	}

	fmt.Printf("Unfollowed feed '%s'\n", feed.Name)
	return nil
}
