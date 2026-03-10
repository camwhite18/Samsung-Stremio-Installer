package certificate

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"time"

	"github.com/camwhite18/stremio2samsung/internal/config"
)

// SamsungAuth holds the OAuth response from Samsung sign-in.
type SamsungAuth struct {
	AccessToken          string `json:"access_token"`
	TokenType            string `json:"token_type"`
	AccessTokenExpiresIn int    `json:"access_token_expires_in"`
	RefreshToken         string `json:"refresh_token"`
	UserID               string `json:"userId"`
	ClientID             string `json:"client_id"`
	Email                string `json:"inputEmailID"`
	APIServerURL         string `json:"api_server_url"`
	AuthServerURL        string `json:"auth_server_url"`
}

// PerformSamsungLogin starts the Samsung OAuth flow:
// 1. Starts a local HTTP server on port 4794
// 2. Opens the Samsung sign-in page in the browser
// 3. Waits for the OAuth callback
func PerformSamsungLogin() (*SamsungAuth, error) {
	authChan := make(chan *SamsungAuth, 1)
	errChan := make(chan error, 1)

	mux := http.NewServeMux()
	server := &http.Server{
		Addr:    fmt.Sprintf(":%d", config.SamsungLoginCallbackPort),
		Handler: mux,
	}

	mux.HandleFunc("/signin/callback", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		if err := r.ParseForm(); err != nil {
			errChan <- fmt.Errorf("parsing form: %w", err)
			return
		}

		code := r.FormValue("code")
		if code == "" {
			errChan <- fmt.Errorf("no code in callback")
			return
		}

		decoded, err := url.QueryUnescape(code)
		if err != nil {
			errChan <- fmt.Errorf("decoding code: %w", err)
			return
		}

		var auth SamsungAuth
		if err := json.Unmarshal([]byte(decoded), &auth); err != nil {
			errChan <- fmt.Errorf("parsing auth JSON: %w", err)
			return
		}

		// Send success response to browser
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<html><body><h2>Login successful!</h2><p>You can close this window and return to the terminal.</p><script>window.close()</script></body></html>`)

		authChan <- &auth
	})

	// Start server
	go func() {
		if err := server.ListenAndServe(); err != http.ErrServerClosed {
			errChan <- fmt.Errorf("callback server: %w", err)
		}
	}()

	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		server.Shutdown(ctx)
	}()

	// Build and open login URL
	loginURL := fmt.Sprintf("%s?clientId=%s&redirect_uri=http://localhost:%d/signin/callback&state=%s&tokenType=TOKEN",
		config.SamsungSignInURL, config.OAuthClientID, config.SamsungLoginCallbackPort, config.OAuthState)

	fmt.Println("\nOpening Samsung login in your browser...")
	fmt.Printf("If the browser doesn't open, visit:\n%s\n\n", loginURL)
	openBrowser(loginURL)

	// Wait for callback with timeout
	fmt.Println("Waiting for Samsung login...")
	select {
	case auth := <-authChan:
		fmt.Println("Samsung login successful!")
		return auth, nil
	case err := <-errChan:
		return nil, err
	case <-time.After(5 * time.Minute):
		return nil, fmt.Errorf("Samsung login timed out after 5 minutes")
	}
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	cmd.Start()
}
