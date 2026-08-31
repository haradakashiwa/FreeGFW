package controllers

import (
	"freegfw/database"
	"freegfw/models"
	"freegfw/services"
	"freegfw/utils"
	"log"
	"net/http"
	"net/url"

	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/gin-gonic/gin"
	"gopkg.in/yaml.v3"
)

func userProfileResponse(user *models.User, content string) (gin.H, error) {
	generated, err := services.BuildGeneratedClashConfig(user.UUID)
	if err != nil {
		return nil, err
	}
	effective, err := services.MergeClashConfig(content, generated)
	if err != nil {
		return nil, err
	}
	effectiveYAML, err := services.RenderClashConfig(effective)
	if err != nil {
		return nil, err
	}
	generatedProxies, _ := generated["proxies"].([]map[string]interface{})
	proxyNames := make([]string, 0, len(generatedProxies))
	for _, item := range generatedProxies {
		if name, ok := item["name"].(string); ok {
			proxyNames = append(proxyNames, name)
		}
	}
	return gin.H{
		"user":              gin.H{"id": user.ID, "uuid": user.UUID, "username": user.Username},
		"content":           content,
		"effective":         string(effectiveYAML),
		"generated_proxies": proxyNames,
	}, nil
}

func GetUserProfile(c *gin.Context) {
	user, err := services.GetUserClashProfile(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "用户不存在"})
		return
	}
	result, err := userProfileResponse(user, string(user.ClashConfig))
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, result)
}

func PreviewUserProfile(c *gin.Context) {
	user, err := services.GetUserClashProfile(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "用户不存在"})
		return
	}
	var payload struct {
		Content string `json:"content"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, services.MaxClashConfigBytes+1024)
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	result, err := userProfileResponse(user, payload.Content)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, result)
}

func UpdateUserProfile(c *gin.Context) {
	user, err := services.GetUserClashProfile(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "用户不存在"})
		return
	}
	var payload struct {
		Content string `json:"content"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, services.MaxClashConfigBytes+1024)
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if _, err := userProfileResponse(user, payload.Content); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}
	if err := services.SaveUserClashProfile(c.Param("id"), payload.Content); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	result, _ := userProfileResponse(user, payload.Content)
	c.JSON(http.StatusOK, gin.H{"success": true, "profile": result})
}

func DeleteUserProfile(c *gin.Context) {
	if err := services.SaveUserClashProfile(c.Param("id"), ""); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "用户不存在"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

func AddUsers(c *gin.Context) {
	var payload struct {
		Count      int    `json:"count"`
		Title      string `json:"title"`
		Name       string `json:"name"`
		Username   string `json:"username"`
		SpeedLimit uint64 `json:"speedLimit"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	log.Printf("AddUsers payload: %+v", payload)

	title := payload.Title
	if title == "" {
		title = payload.Name
	}
	if title == "" {
		title = payload.Username
	}

	if payload.Count == 0 && title != "" {
		payload.Count = 1
	}

	if payload.Count > 0 && title != "" {
		for i := 0; i < payload.Count; i++ {
			var exists int64
			database.DB.Model(&models.User{}).Where("username = ?", title).Count(&exists)
			if exists > 0 {
				c.JSON(http.StatusBadRequest, gin.H{"error": "Username already exists"})
				return
			}
			user := models.User{
				Username:   title,
				UUID:       utils.RandomUUID(),
				SpeedLimit: payload.SpeedLimit,
			}
			if err := database.DB.Create(&user).Error; err != nil {
				log.Println("Failed to create user in DB:", err)
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
		}
		core := services.NewCoreService()
		if err := core.Refresh(); err != nil {
			log.Println("Failed to refresh core:", err)
		}
		if err := core.HotReloadUsers(); err != nil {
			log.Println("Hot reload failed, fallback to restart:", err)
			core.Restart()
		}
	} else {
		log.Println("Invalid payload: count or title missing")
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid payload: count or title/name/username required"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

func UpdateUser(c *gin.Context) {
	id := c.Param("id")
	var payload struct {
		Username   *string `json:"username"`
		SpeedLimit *uint64 `json:"speedLimit"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var user models.User
	if err := database.DB.First(&user, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "User not found"})
		return
	}

	if payload.Username != nil && *payload.Username != "" {
		user.Username = *payload.Username
	}
	if payload.SpeedLimit != nil {
		user.SpeedLimit = *payload.SpeedLimit
	}

	if err := database.DB.Save(&user).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	core := services.NewCoreService()
	core.Refresh()
	if err := core.HotReloadUsers(); err != nil {
		log.Println("Hot reload failed, fallback to restart:", err)
		core.Restart()
	}

	c.JSON(http.StatusOK, gin.H{"success": true})
}

func GetUsers(c *gin.Context) {
	var users []models.User
	database.DB.Find(&users)
	c.JSON(http.StatusOK, users)
}

func DeleteUser(c *gin.Context) {
	id := c.Param("id")
	database.DB.Delete(&models.User{}, id)
	core := services.NewCoreService()
	core.Refresh()
	if err := core.HotReloadUsers(); err != nil {
		log.Println("Hot reload failed, fallback to restart:", err)
		core.Restart()
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

func GetSubscribe(c *gin.Context) {
	uuid := c.Param("uuid")

	var user models.User
	if err := database.DB.Where("uuid = ?", uuid).First(&user).Error; err != nil {
		c.String(http.StatusNotFound, "")
		return
	}

	// Browser detection
	ua := strings.ToLower(c.GetHeader("User-Agent"))
	isBrowser := strings.Contains(ua, "mozilla") &&
		!strings.Contains(ua, "clash") &&
		!strings.Contains(ua, "mihomo") &&
		!strings.Contains(ua, "shadowrocket") &&
		!strings.Contains(ua, "hiddify") &&
		!strings.Contains(ua, "stash") &&
		!strings.Contains(ua, "quantumult")

	if isBrowser {
		var tS models.Setting
		database.DB.Where("key = ?", "title").Limit(1).Find(&tS)
		title := "FreeGFW"
		if len(tS.Value) > 0 {
			json.Unmarshal(tS.Value, &title)
		}

		scheme := "http"
		if c.Request.TLS != nil || c.GetHeader("X-Forwarded-Proto") == "https" {
			scheme = "https"
		}
		host := c.Request.Host
		fullURL := fmt.Sprintf("%s://%s%s", scheme, host, c.Request.RequestURI)
		encodedURL := url.QueryEscape(fullURL)
		encodedName := url.QueryEscape(title)
		subB64 := base64.StdEncoding.EncodeToString([]byte(fullURL + "#" + title))

		html := fmt.Sprintf(`<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>%s</title>
<style>
body { font-family: system-ui, -apple-system, sans-serif; display: flex; flex-direction: column; align-items: center; justify-content: center; height: 100vh; margin: 0; background: #f9f9f9; }
.card { background: white; padding: 2rem; border-radius: 16px; box-shadow: 0 4px 20px rgba(0,0,0,0.08); width: 90%%; max-width: 400px; text-align: center; }
h1 { font-size: 1.5rem; margin-bottom: 2rem; color: #1a1a1a; font-weight: 700; }
.btn { display: block; width: 100%%; padding: 14px 0; margin-bottom: 12px; border-radius: 12px; font-weight: 600; text-decoration: none; color: white; transition: opacity 0.2s, transform 0.1s; box-sizing: border-box; box-shadow: 0 2px 4px rgba(0,0,0,0.1); }
.btn:active { transform: scale(0.98); }
.btn:hover { opacity: 0.9; }
.sr { background: linear-gradient(135deg, #3b82f6, #2563eb); }
.hf { background: linear-gradient(135deg, #8b5cf6, #7c3aed); }
.cl { background: linear-gradient(135deg, #10b981, #059669); }
</style>
</head>
<body>
<div class="card">
<h1>%s</h1>
<a href="sub://%s" class="btn sr">导入到小火箭</a>
<a href="hiddify://import/%s" class="btn hf">导入到Hiddify</a>
<a href="clash://install-config?url=%s&name=%s" class="btn cl">导入到Clash</a>
</div>
</body>
</html>`, title, title, subB64, fullURL, encodedURL, encodedName)

		c.Header("Content-Type", "text/html; charset=utf-8")
		c.String(http.StatusOK, html)
		return
	}

	var s models.Setting
	database.DB.Where("key = ?", "server").Limit(1).Find(&s)
	// If local server is not configured, we might still have remote links, but proceeding with caution.
	var localServer map[string]interface{}
	// Try unmarshal directly or as stringified json
	if len(s.Value) > 0 {
		if err := json.Unmarshal(s.Value, &localServer); err != nil {
			var str string
			if err2 := json.Unmarshal(s.Value, &str); err2 == nil {
				json.Unmarshal([]byte(str), &localServer)
			}
		}
	}

	var ipS models.Setting
	database.DB.Where("key = ?", "ip").Limit(1).Find(&ipS)
	var localIP string
	json.Unmarshal(ipS.Value, &localIP)

	var tS models.Setting
	database.DB.Where("key = ?", "title").Limit(1).Find(&tS)
	title := "FreeGFW"
	if len(tS.Value) > 0 {
		json.Unmarshal(tS.Value, &title)
	}

	if localIP == "" {
		// Fallback to request host if IP is not set
		host := c.Request.Host
		if strings.Contains(host, ":") {
			host = strings.Split(host, ":")[0]
		}
		localIP = host
	}

	var links []string
	var clashProxies []map[string]interface{}
	userAgent := strings.ToLower(c.GetHeader("User-Agent"))
	isClash := strings.Contains(userAgent, "clash") || strings.Contains(userAgent, "mihomo")

	generateLink := func(server map[string]interface{}, ip, titleAlias string) string {
		if server == nil {
			return ""
		}
		serverType, _ := server["type"].(string)
		portVal := server["listen_port"]
		port := fmt.Sprintf("%v", portVal)

		// Handles float64 from json
		if f, ok := portVal.(float64); ok {
			port = fmt.Sprintf("%d", int(f))
		}

		if isClash {
			if p := utils.ToClashProxy(server, ip, port, uuid, titleAlias); p != nil {
				clashProxies = append(clashProxies, p)
			}
		}

		tlsConfig, _ := server["tls"].(map[string]interface{})
		isTLS := false
		serverName := ""
		isReality := false
		realityPub := ""
		realitySid := ""

		if tlsConfig != nil && tlsConfig["enabled"] == true {
			isTLS = true
			serverName, _ = tlsConfig["server_name"].(string)
			if serverName == "" {
				serverName = ip
			}

			if reality, ok := tlsConfig["reality"].(map[string]interface{}); ok {
				if rEnabled, ok := reality["enabled"].(bool); ok && rEnabled {
					isReality = true
					if pk, ok := reality["public_key"].(string); ok {
						realityPub = pk
					}
					// If public key is missing in config, try fallback to DB setting?
					// Only for local node. Remote nodes depend on synced config.
					if realityPub == "" {
						var pkS models.Setting
						database.DB.Where("key = ?", "reality_public_key").Limit(1).Find(&pkS)
						json.Unmarshal(pkS.Value, &realityPub)
					}

					if sids, ok := reality["short_id"].([]interface{}); ok && len(sids) > 0 {
						if sid, ok := sids[0].(string); ok {
							realitySid = sid
						}
					}
				}
			}
		}

		// Handle IPv6 formatting for URI authority
		hostname := ip
		if strings.Contains(ip, ":") && !strings.HasPrefix(ip, "[") {
			hostname = "[" + ip + "]"
		}

		transport, _ := server["transport"].(map[string]interface{})
		netType := "tcp" // default
		path := ""
		host := ""

		if transport != nil {
			if t, ok := transport["type"].(string); ok && t != "" {
				netType = t
			}
			if p, ok := transport["path"].(string); ok && p != "" {
				path = p
			}
			if h, ok := transport["host"].(string); ok && h != "" {
				host = h
			} else if hVal, ok := transport["host"].([]interface{}); ok && len(hVal) > 0 {
				if s, ok := hVal[0].(string); ok {
					host = s
				}
			}
		}

		var link string
		switch serverType {
		case "vmess":
			v := map[string]interface{}{
				"v":    "2",
				"ps":   titleAlias,
				"add":  ip,
				"port": port,
				"id":   uuid,
				"aid":  "0",
				"scy":  "auto",
				"net":  netType,
				"type": "none",
				"host": host,
				"path": path,
				"tls":  "",
			}
			if isTLS {
				v["tls"] = "tls"
				if serverName != "" {
					v["sni"] = serverName
				}
			}
			b, _ := json.Marshal(v)
			link = "vmess://" + base64.StdEncoding.EncodeToString(b)

		case "vless":
			// vless://uuid@ip:port?security=reality&sni=...&fp=...&type=tcp&headerType=none#title
			flowVal, _ := server["flow"].(string)

			params := []string{}
			if isTLS {
				if isReality {
					params = append(params, "security=reality")
					params = append(params, "sni="+serverName)
					if realityPub != "" {
						params = append(params, "pbk="+realityPub)
					}
					if realitySid != "" {
						params = append(params, "sid="+realitySid)
					}
					params = append(params, "fp=chrome")
				} else {
					params = append(params, "security=tls")
					params = append(params, "sni="+serverName)
				}
				if flowVal != "" {
					params = append(params, "flow="+flowVal)
				}
			} else {
				params = append(params, "security=none")
			}
			params = append(params, "type="+netType)
			if path != "" {
				params = append(params, "path="+url.QueryEscape(path))
			}
			if host != "" {
				params = append(params, "host="+url.QueryEscape(host))
			}

			link = fmt.Sprintf("vless://%s@%s:%s?%s#%s", uuid, hostname, port, strings.Join(params, "&"), titleAlias)

		case "trojan":
			params := []string{}
			if isTLS {
				params = append(params, "security=tls")
				params = append(params, "sni="+serverName)
			}
			link = fmt.Sprintf("trojan://%s@%s:%s?%s#%s", uuid, hostname, port, strings.Join(params, "&"), titleAlias)

		case "shadowsocks":
			method, _ := server["method"].(string)
			userInfo := fmt.Sprintf("%s:%s", method, uuid) // uuid used as password
			base64User := base64.URLEncoding.EncodeToString([]byte(userInfo))
			link = fmt.Sprintf("ss://%s@%s:%s#%s", base64User, hostname, port, titleAlias)

		case "tuic":
			// tuic implementation
		case "hysteria2":
			params := []string{}
			if isTLS {
				params = append(params, "sni="+serverName)
				params = append(params, "alpn=h3")
			}
			link = fmt.Sprintf("hy2://%s@%s:%s?%s#%s", uuid, hostname, port, strings.Join(params, "&"), titleAlias)

		case "naive":
			b64Data := base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf("%s:%s@%s:%s", user.Username, uuid, hostname, port)))
			link = fmt.Sprintf("http2://%s?padding=1&method=auto&peer=%s#%s", b64Data, serverName, titleAlias)

		case "anytls":
			params := []string{}
			if isTLS && serverName != "" {
				params = append(params, "sni="+url.QueryEscape(serverName))
			}
			query := ""
			if len(params) > 0 {
				query = "?" + strings.Join(params, "&")
			}
			link = fmt.Sprintf("anytls://%s@%s:%s%s#%s", url.QueryEscape(uuid), hostname, port, query, titleAlias)
		}
		return link
	}

	// Add local node if configured
	if localServer != nil {
		if l := generateLink(localServer, localIP, title); l != "" {
			links = append(links, l)
		}
	}

	// Fetch remote links
	var remoteLinks []models.Link
	// We only care about links that have successfully synced
	database.DB.Where("last_sync_status = ?", "success").Find(&remoteLinks)

	for _, rl := range remoteLinks {
		var remoteServer map[string]interface{}
		if err := json.Unmarshal(rl.Server, &remoteServer); err == nil {
			ip := ""
			if rl.IP != nil {
				ip = *rl.IP
			}

			itemTitle := ""
			if t, ok := remoteServer["title"].(string); ok && t != "" {
				itemTitle = t
			} else {
				itemTitle = title
				if ip != "" && ip != localIP {
					itemTitle = fmt.Sprintf("%s (%s)", title, ip)
				}
			}

			if l := generateLink(remoteServer, ip, itemTitle); l != "" {
				links = append(links, l)
			}
		}
	}

	if isClash {
		clashConfig := utils.GenClashConfig(clashProxies)
		var userProfile models.User
		if database.DB.Where("uuid = ?", uuid).First(&userProfile).Error == nil && len(userProfile.ClashConfig) > 0 {
			merged, mergeErr := services.MergeClashConfig(string(userProfile.ClashConfig), clashConfig)
			if mergeErr != nil {
				c.JSON(http.StatusUnprocessableEntity, gin.H{"error": mergeErr.Error()})
				return
			}
			clashConfig = merged
		}
		y, err := yaml.Marshal(clashConfig)
		if err == nil {
			c.Header("Content-Type", "text/yaml; charset=utf-8")
			c.String(http.StatusOK, string(y))
			return
		}
		log.Println("Failed to marshal clash config:", err)
	}

	c.String(http.StatusOK, base64.StdEncoding.EncodeToString([]byte(strings.Join(links, "\n"))))
}
