package handlers

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/gin-gonic/gin"
	"github.com/prachin77/insight-hub/db"
	"github.com/prachin77/insight-hub/models"
	"github.com/prachin77/insight-hub/utils"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/github"
	"google.golang.org/api/idtoken"
)

func Register(c *gin.Context) {
	var req models.User
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.NewErrorResponse(err.Error(), nil))
		return
	}

	// Backend validation: username length and password strength
	if len(req.Username) < 3 || len(req.Username) > 20 {
		c.JSON(http.StatusBadRequest, models.NewErrorResponse("username must be between 3 and 20 characters", nil))
		return
	}
	if !isStrongPassword(req.Password) {
		c.JSON(http.StatusBadRequest, models.NewErrorResponse("password must be at least 8 characters and include one uppercase letter and one special character", nil))
		return
	}

	userID, err := db.CreateUser(c.Request.Context(), &req)
	if err != nil {
		c.JSON(http.StatusBadRequest, models.NewErrorResponse(err.Error(), nil))
		return
	}

	// Set auth cookie valid for 10 minutes using Document ID
	cookie := utils.NewAuthCookie(userID)
	http.SetCookie(c.Writer, &cookie)

	c.JSON(http.StatusOK, models.NewSuccessResponse("registration successful", gin.H{
		"id":       userID,
		"fullName": req.FullName,
		"email":    req.Email,
		"username": req.Username,
	}))
}

func Login(c *gin.Context) {
	var req models.User
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.NewErrorResponse(err.Error(), nil))
		return
	}

	userID, err := db.ValidateUser(c.Request.Context(), req.Email, req.Password)
	if err != nil {
		c.JSON(http.StatusUnauthorized, models.NewErrorResponse(err.Error(), nil))
		return
	}

	// Fetch full user details after successful login
	user, err := db.GetUserByID(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.NewErrorResponse("failed to fetch user details", nil))
		return
	}

	// Set auth cookie
	cookie := utils.NewAuthCookie(userID)
	http.SetCookie(c.Writer, &cookie)

	c.JSON(http.StatusOK, models.NewSuccessResponse("login successful", gin.H{
		"id":         userID,
		"email":      user.Email,
		"username":   user.Username,
		"fullName":   user.FullName,
		"noOfBlogs":  user.NoOfBlogs,
		"followers":  user.Followers,
		"followings": user.Followings,
	}))
}

func GetUser(c *gin.Context) {
	username := c.Param("username")
	if username == "" {
		c.JSON(http.StatusBadRequest, models.NewErrorResponse("username is required", nil))
		return
	}

	user, err := db.GetUserByUsername(c.Request.Context(), username)
	if err != nil {
		c.JSON(http.StatusNotFound, models.NewErrorResponse(err.Error(), nil))
		return
	}

	c.JSON(http.StatusOK, models.NewSuccessResponse("user fetched successfully", user))
}

func GetUserByIDHandler(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, models.NewErrorResponse("id is required", nil))
		return
	}

	user, err := db.GetUserByID(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusNotFound, models.NewErrorResponse(err.Error(), nil))
		return
	}

	// Also set the ID field so frontend can use it
	user.ID = id
	c.JSON(http.StatusOK, models.NewSuccessResponse("user fetched successfully", user))
}

func Logout(c *gin.Context) {
	// Clear auth cookie by setting it with immediate expiration
	cookie := utils.NewAuthCookie("")
	cookie.MaxAge = -1
	cookie.Expires = time.Now().Add(-1 * time.Hour)
	http.SetCookie(c.Writer, &cookie)

	c.JSON(http.StatusOK, models.NewSuccessResponse("logout successful", nil))
}

func isStrongPassword(pw string) bool {
	if len(pw) < 8 {
		return false
	}
	var hasUpper, hasSpecial bool
	for _, ch := range pw {
		switch {
		case unicode.IsUpper(ch):
			hasUpper = true
		case unicode.IsPunct(ch) || unicode.IsSymbol(ch):
			hasSpecial = true
		}
	}
	return hasUpper && hasSpecial
}

func GoogleAuth(c *gin.Context) {
	var req struct {
		Credential string `json:"credential"`
		Type       string `json:"type"` // "login" or "signup"
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.NewErrorResponse("invalid request body", nil))
		return
	}

	clientID := os.Getenv("GOOGLE_CLIENT_ID")
	if clientID == "" {
		c.JSON(http.StatusInternalServerError, models.NewErrorResponse("GOOGLE_CLIENT_ID not set", nil))
		return
	}

	var email, name, sub string
	if strings.Count(req.Credential, ".") != 2 {
		// It is an access token, fetch user info from google endpoint
		resp, err := http.Get("https://www.googleapis.com/oauth2/v3/userinfo?access_token=" + req.Credential)
		if err != nil {
			c.JSON(http.StatusUnauthorized, models.NewErrorResponse("failed to fetch user info with access token", nil))
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			c.JSON(http.StatusUnauthorized, models.NewErrorResponse("invalid access token", nil))
			return
		}
		var googleUser struct {
			Email string `json:"email"`
			Name  string `json:"name"`
			Sub   string `json:"sub"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&googleUser); err != nil {
			c.JSON(http.StatusUnauthorized, models.NewErrorResponse("failed to decode google response", nil))
			return
		}
		email = googleUser.Email
		name = googleUser.Name
		sub = googleUser.Sub
	} else {
		// It is an ID Token (JWT)
		payload, err := idtoken.Validate(context.Background(), req.Credential, clientID)
		if err != nil {
			fmt.Println("Error validating token:", err)
			c.JSON(http.StatusUnauthorized, models.NewErrorResponse("invalid google token", nil))
			return
		}
		email = payload.Claims["email"].(string)
		name = payload.Claims["name"].(string)
		sub = payload.Claims["sub"].(string)
	}

	// 1. Check if user exists
	user, err := db.GetUserByEmail(c.Request.Context(), email)
	var userID string

	if err != nil {
		// User doesn't exist
		if req.Type == "login" {
			c.JSON(http.StatusNotFound, models.NewErrorResponse("Account not found. Please sign up first.", nil))
			return
		}

		// 2. User doesn't exist, create new one (Sign-Up flow)
		username := strings.ToLower(strings.ReplaceAll(name, " ", ""))
		// Basic check for username collision or just use email prefix
		if len(username) < 3 {
			username = strings.Split(email, "@")[0]
		}

		newUser := &models.User{
			Email:        email,
			FullName:     name,
			Username:     username,
			AuthProvider: "google",
			ProviderID:   sub,
			CreatedAt:    time.Now(),
			LastSeen:     time.Now(),
		}

		userID, err = db.CreateUser(c.Request.Context(), newUser)
		if err != nil {
			c.JSON(http.StatusInternalServerError, models.NewErrorResponse("failed to create user", nil))
			return
		}
		user = newUser
		user.ID = userID
	} else {
		// User exists
		if req.Type == "signup" {
			c.JSON(http.StatusBadRequest, models.NewErrorResponse("Account already exists. Please sign in.", nil))
			return
		}

		// 3. User exists, allow login
		userID = user.ID
		if user.AuthProvider == "" {
			// Optional: Update existing user to link google account if they used email/pass before
			// user.AuthProvider = "google"
			// user.ProviderID = sub
			// db.UpdateUser(c.Request.Context(), user) 
		}
	}

	// 4. Generate internal JWT
	token, err := utils.GenerateJWT(userID, email)
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.NewErrorResponse("failed to generate token", nil))
		return
	}

	// 5. Set auth cookie
	cookie := utils.NewAuthCookie(userID)
	http.SetCookie(c.Writer, &cookie)

	c.JSON(http.StatusOK, models.NewSuccessResponse("google login successful", gin.H{
		"token": token,
		"user": gin.H{
			"id":         userID,
			"email":      user.Email,
			"username":   user.Username,
			"fullName":   user.FullName,
			"noOfBlogs":  user.NoOfBlogs,
			"followers":  user.Followers,
			"followings": user.Followings,
		},
	}))
}

// AuthMe returns the current session user using auth_token cookie.
func AuthMe(c *gin.Context) {
	cookie, err := c.Request.Cookie("auth_token")
	if err != nil || cookie.Value == "" {
		c.JSON(http.StatusUnauthorized, models.NewErrorResponse("not authenticated", nil))
		return
	}

	user, err := db.GetUserByID(c.Request.Context(), cookie.Value)
	if err != nil {
		c.JSON(http.StatusUnauthorized, models.NewErrorResponse("invalid session", nil))
		return
	}
	user.ID = cookie.Value

	c.JSON(http.StatusOK, models.NewSuccessResponse("session user fetched", gin.H{
		"id":         user.ID,
		"email":      user.Email,
		"username":   user.Username,
		"fullName":   user.FullName,
		"noOfBlogs":  user.NoOfBlogs,
		"followers":  user.Followers,
		"followings": user.Followings,
	}))
}

func githubOAuthConfig() (*oauth2.Config, string, error) {
	clientID := strings.TrimSpace(os.Getenv("GITHUB_CLIENT_ID"))
	clientSecret := strings.TrimSpace(os.Getenv("GITHUB_CLIENT_SECRET"))
	callbackURL := strings.TrimSpace(os.Getenv("GITHUB_CALLBACK_URL"))
	if clientID == "" || clientSecret == "" || callbackURL == "" {
		return nil, "", fmt.Errorf("missing GitHub OAuth env vars (GITHUB_CLIENT_ID, GITHUB_CLIENT_SECRET, GITHUB_CALLBACK_URL)")
	}

	frontendURL := strings.TrimRight(strings.TrimSpace(os.Getenv("FRONTEND_URL")), "/")
	if frontendURL == "" {
		frontendURL = "http://localhost:5173"
	}

	return &oauth2.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		RedirectURL:  callbackURL,
		Scopes:       []string{"read:user", "user:email"},
		Endpoint:     github.Endpoint,
	}, frontendURL, nil
}

func randomState(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	// URL-safe base64 without padding
	return strings.TrimRight(base64URLEncode(b), "="), nil
}

func base64URLEncode(b []byte) string {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	out := make([]byte, 0, (len(b)*4+2)/3)
	var val uint
	var valb int
	for _, c := range b {
		val = (val << 8) | uint(c)
		valb += 8
		for valb >= 6 {
			out = append(out, alphabet[(val>>(uint(valb-6)))&0x3F])
			valb -= 6
		}
	}
	if valb > 0 {
		out = append(out, alphabet[(val<<(uint(6-valb)))&0x3F])
	}
	return string(out)
}

// GitHubStart starts the OAuth redirect.
func GitHubStart(c *gin.Context) {
	oauthCfg, _, err := githubOAuthConfig()
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.NewErrorResponse(err.Error(), nil))
		return
	}

	flowType := c.Query("type")
	if flowType != "signup" && flowType != "login" {
		flowType = "login"
	}

	state, err := randomState(32)
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.NewErrorResponse("failed to create oauth state", nil))
		return
	}

	// store state in HttpOnly cookie for CSRF protection
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     "github_oauth_state",
		Value:    state + "|" + flowType,
		Path:     "/",
		HttpOnly: true,
		Secure:   false,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Now().Add(10 * time.Minute),
	})

	authURL := oauthCfg.AuthCodeURL(state, oauth2.AccessTypeOnline)
	c.Redirect(http.StatusFound, authURL)
}

// GitHubCallback completes OAuth, creates/loads user, sets cookie, and redirects to frontend.
func GitHubCallback(c *gin.Context) {
	oauthCfg, frontendURL, err := githubOAuthConfig()
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.NewErrorResponse(err.Error(), nil))
		return
	}

	code := c.Query("code")
	state := c.Query("state")
	if code == "" || state == "" {
		c.JSON(http.StatusBadRequest, models.NewErrorResponse("missing code/state", nil))
		return
	}

	stateCookie, err := c.Request.Cookie("github_oauth_state")
	if err != nil || stateCookie.Value == "" {
		c.JSON(http.StatusBadRequest, models.NewErrorResponse("missing oauth state cookie", nil))
		return
	}

	parts := strings.SplitN(stateCookie.Value, "|", 2)
	expectedState := parts[0]
	flowType := "login"
	if len(parts) == 2 && (parts[1] == "login" || parts[1] == "signup") {
		flowType = parts[1]
	}
	if state != expectedState {
		c.JSON(http.StatusBadRequest, models.NewErrorResponse("invalid oauth state", nil))
		return
	}

	// exchange code for token
	tok, err := oauthCfg.Exchange(c.Request.Context(), code)
	if err != nil {
		c.JSON(http.StatusUnauthorized, models.NewErrorResponse("failed to exchange github code", nil))
		return
	}

	client := oauthCfg.Client(c.Request.Context(), tok)

	// fetch GitHub user profile
	userResp, err := client.Get("https://api.github.com/user")
	if err != nil {
		c.JSON(http.StatusUnauthorized, models.NewErrorResponse("failed to fetch github user", nil))
		return
	}
	defer userResp.Body.Close()

	if userResp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(userResp.Body)
		c.JSON(http.StatusUnauthorized, models.NewErrorResponse("github user fetch failed: "+string(body), nil))
		return
	}

	var ghUser struct {
		ID    int64  `json:"id"`
		Login string `json:"login"`
		Name  string `json:"name"`
		Email string `json:"email"`
	}
	if err := json.NewDecoder(userResp.Body).Decode(&ghUser); err != nil {
		c.JSON(http.StatusUnauthorized, models.NewErrorResponse("failed to decode github user", nil))
		return
	}

	email := strings.TrimSpace(ghUser.Email)
	if email == "" {
		// fetch primary verified email
		emResp, err := client.Get("https://api.github.com/user/emails")
		if err == nil && emResp != nil {
			defer emResp.Body.Close()
			if emResp.StatusCode == http.StatusOK {
				var emails []struct {
					Email    string `json:"email"`
					Primary  bool   `json:"primary"`
					Verified bool   `json:"verified"`
				}
				if err := json.NewDecoder(emResp.Body).Decode(&emails); err == nil {
					for _, e := range emails {
						if e.Primary && e.Verified && strings.TrimSpace(e.Email) != "" {
							email = strings.TrimSpace(e.Email)
							break
						}
					}
					if email == "" {
						for _, e := range emails {
							if e.Verified && strings.TrimSpace(e.Email) != "" {
								email = strings.TrimSpace(e.Email)
								break
							}
						}
					}
				}
			}
		}
	}

	if email == "" {
		c.JSON(http.StatusUnauthorized, models.NewErrorResponse("github account has no accessible email", nil))
		return
	}

	fullName := strings.TrimSpace(ghUser.Name)
	if fullName == "" {
		fullName = strings.TrimSpace(ghUser.Login)
	}

	providerID := strconv.FormatInt(ghUser.ID, 10)

	// load or create user
	user, err := db.GetUserByEmail(c.Request.Context(), email)
	var userID string

	if err != nil {
		if flowType == "login" {
			c.JSON(http.StatusNotFound, models.NewErrorResponse("Account not found. Please sign up first.", nil))
			return
		}

		username := strings.ToLower(strings.TrimSpace(ghUser.Login))
		if username == "" {
			username = strings.Split(email, "@")[0]
		}
		newUser := &models.User{
			Email:        email,
			FullName:     fullName,
			Username:     username,
			AuthProvider: "github",
			ProviderID:   providerID,
			CreatedAt:    time.Now(),
			LastSeen:     time.Now(),
		}
		userID, err = db.CreateUser(c.Request.Context(), newUser)
		if err != nil {
			c.JSON(http.StatusInternalServerError, models.NewErrorResponse("failed to create user", nil))
			return
		}
		user = newUser
		user.ID = userID
	} else {
		if flowType == "signup" {
			c.JSON(http.StatusBadRequest, models.NewErrorResponse("Account already exists. Please sign in.", nil))
			return
		}
		userID = user.ID
	}

	// set auth cookie (same cookie used elsewhere)
	cookie := utils.NewAuthCookie(userID)
	http.SetCookie(c.Writer, &cookie)

	// clear oauth state cookie
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     "github_oauth_state",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
	})

	cb, _ := url.Parse(frontendURL + "/oauth/callback")
	c.Redirect(http.StatusFound, cb.String())
}
