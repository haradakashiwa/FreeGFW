package controllers

import (
	"encoding/json"
	"fmt"
	"freegfw/database"
	"freegfw/models"
	"freegfw/services"
	"net/http"

	"github.com/gin-gonic/gin"
)

var editableServerKeys = map[string]bool{
	"listen": true, "listen_port": true, "flow": true, "method": true,
	"up_mbps": true, "down_mbps": true, "ignore_client_bandwidth": true,
	"tls": true, "transport": true,
}

func editableServerConfig(server map[string]interface{}) map[string]interface{} {
	result := map[string]interface{}{}
	for _, key := range []string{"type", "listen", "listen_port", "flow", "method", "up_mbps", "down_mbps", "ignore_client_bandwidth"} {
		if value, exists := server[key]; exists {
			result[key] = value
		}
	}
	if tls, ok := server["tls"].(map[string]interface{}); ok {
		filteredTLS := map[string]interface{}{}
		for _, key := range []string{"enabled", "server_name"} {
			if value, exists := tls[key]; exists {
				filteredTLS[key] = value
			}
		}
		if reality, ok := tls["reality"].(map[string]interface{}); ok {
			filteredReality := map[string]interface{}{}
			if value, exists := reality["enabled"]; exists {
				filteredReality["enabled"] = value
			}
			if handshake, ok := reality["handshake"].(map[string]interface{}); ok {
				filteredHandshake := map[string]interface{}{}
				for _, key := range []string{"server", "server_port"} {
					if value, exists := handshake[key]; exists {
						filteredHandshake[key] = value
					}
				}
				filteredReality["handshake"] = filteredHandshake
			}
			filteredTLS["reality"] = filteredReality
		}
		result["tls"] = filteredTLS
	}
	if transport, ok := server["transport"].(map[string]interface{}); ok {
		filteredTransport := map[string]interface{}{}
		for _, key := range []string{"type", "path"} {
			if value, exists := transport[key]; exists {
				filteredTransport[key] = value
			}
		}
		result["transport"] = filteredTransport
	}
	return result
}

func GetServerConfig(c *gin.Context) {
	var setting models.Setting
	database.DB.Where("key = ?", "server").Limit(1).Find(&setting)
	var server map[string]interface{}
	if len(setting.Value) == 0 || json.Unmarshal(setting.Value, &server) != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "服务端配置不存在"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"config": editableServerConfig(server)})
}

func validateServerPatch(patch map[string]interface{}) error {
	for key := range patch {
		if !editableServerKeys[key] || key == "type" || key == "users" {
			return fmt.Errorf("不允许修改服务端字段: %s", key)
		}
	}
	if tls, exists := patch["tls"]; exists {
		tlsMap, ok := tls.(map[string]interface{})
		if !ok {
			return fmt.Errorf("tls 必须是对象")
		}
		for key, value := range tlsMap {
			if key != "enabled" && key != "server_name" && key != "reality" {
				return fmt.Errorf("不允许修改 tls.%s", key)
			}
			if key == "reality" {
				reality, ok := value.(map[string]interface{})
				if !ok {
					return fmt.Errorf("tls.reality 必须是对象")
				}
				for realityKey, realityValue := range reality {
					if realityKey != "enabled" && realityKey != "handshake" {
						return fmt.Errorf("不允许修改 tls.reality.%s", realityKey)
					}
					if realityKey == "handshake" {
						handshake, ok := realityValue.(map[string]interface{})
						if !ok {
							return fmt.Errorf("tls.reality.handshake 必须是对象")
						}
						for handshakeKey := range handshake {
							if handshakeKey != "server" && handshakeKey != "server_port" {
								return fmt.Errorf("不允许修改 tls.reality.handshake.%s", handshakeKey)
							}
						}
					}
				}
			}
		}
	}
	if transport, exists := patch["transport"]; exists {
		transportMap, ok := transport.(map[string]interface{})
		if !ok {
			return fmt.Errorf("transport 必须是对象")
		}
		for key := range transportMap {
			if key != "type" && key != "path" {
				return fmt.Errorf("不允许修改 transport.%s", key)
			}
		}
	}
	if port, exists := patch["listen_port"]; exists {
		var value float64
		switch v := port.(type) {
		case float64:
			value = v
		case int:
			value = float64(v)
		default:
			return fmt.Errorf("listen_port 必须是数字")
		}
		if value < 1 || value > 65535 || value != float64(int(value)) {
			return fmt.Errorf("listen_port 必须是 1-65535")
		}
	}
	if listen, exists := patch["listen"]; exists {
		if value, ok := listen.(string); !ok || value == "" {
			return fmt.Errorf("listen 必须是非空字符串")
		}
	}
	return nil
}

func mergeObject(target map[string]interface{}, key string, patch interface{}) {
	patchMap, ok := patch.(map[string]interface{})
	if !ok {
		return
	}
	targetMap, _ := target[key].(map[string]interface{})
	if targetMap == nil {
		targetMap = map[string]interface{}{}
		target[key] = targetMap
	}
	for childKey, childValue := range patchMap {
		if childKey == "reality" || childKey == "handshake" {
			mergeObject(targetMap, childKey, childValue)
		} else {
			targetMap[childKey] = childValue
		}
	}
}

func UpdateServerConfig(c *gin.Context) {
	var patch map[string]interface{}
	if err := c.ShouldBindJSON(&patch); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := validateServerPatch(patch); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}
	var setting models.Setting
	if database.DB.Where("key = ?", "server").Limit(1).Find(&setting).RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "服务端配置不存在"})
		return
	}
	oldValue := append([]byte(nil), setting.Value...)
	var server map[string]interface{}
	if err := json.Unmarshal(setting.Value, &server); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "服务端配置无效"})
		return
	}
	for key, value := range patch {
		if key == "tls" || key == "transport" {
			mergeObject(server, key, value)
		} else {
			server[key] = value
		}
	}
	newValue, _ := json.Marshal(server)
	setting.Value = models.JSON(newValue)
	if err := database.DB.Save(&setting).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	core := services.NewCoreService()
	if err := core.Refresh(); err != nil {
		setting.Value = models.JSON(oldValue)
		database.DB.Save(&setting)
		core.Refresh()
		core.Start()
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}
	if err := core.Start(); err != nil {
		setting.Value = models.JSON(oldValue)
		database.DB.Save(&setting)
		core.Refresh()
		core.Start()
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "config": editableServerConfig(server)})
}

func GetConfigs(c *gin.Context) {
	var serverSettings models.Setting
	database.DB.Where("key = ?", "server").Limit(1).Find(&serverSettings)

	var titleSettings models.Setting
	database.DB.Where("key = ?", "title").Limit(1).Find(&titleSettings)
	title := "FreeGFW"
	if len(titleSettings.Value) > 0 {
		json.Unmarshal(titleSettings.Value, &title)
	}

	var ipSettings models.Setting
	database.DB.Where("key = ?", "ip").Limit(1).Find(&ipSettings)
	var ip string
	if len(ipSettings.Value) > 0 {
		json.Unmarshal(ipSettings.Value, &ip)
	}

	var ipv6Settings models.Setting
	database.DB.Where("key = ?", "ipv6").Limit(1).Find(&ipv6Settings)
	var ipv6 string
	if len(ipv6Settings.Value) > 0 {
		json.Unmarshal(ipv6Settings.Value, &ipv6)
	}

	var passSettings models.Setting
	database.DB.Where("key = ?", "password").Limit(1).Find(&passSettings)
	hasPassword := len(passSettings.Value) > 0

	var sslSettings models.Setting
	database.DB.Where("key = ?", "letsencrypt_domain").Limit(1).Find(&sslSettings)
	ssl := len(sslSettings.Value) > 0

	core := services.NewCoreService()

	// serverSettings.Value is RawMessage (text/string in DB), we might need to unmarshal to object if frontend expects object
	var serverObj interface{}
	if len(serverSettings.Value) > 0 {
		json.Unmarshal(serverSettings.Value, &serverObj)
	}

	var warpEnabledSettings models.Setting
	database.DB.Where("key = ?", "warp_enabled").Limit(1).Find(&warpEnabledSettings)
	warpEnabled := false
	if len(warpEnabledSettings.Value) > 0 {
		json.Unmarshal(warpEnabledSettings.Value, &warpEnabled)
	}

	c.JSON(http.StatusOK, gin.H{
		"server":       serverObj,
		"title":        title,
		"inited":       len(serverSettings.Value) > 0,
		"running":      core.IsRunning(),
		"ip":           ip,
		"ipv6":         ipv6,
		"has_password": hasPassword,
		"ssl":          ssl,
		"warp_enabled": warpEnabled,
	})
}

func UpdateConfig(c *gin.Context) {
	var payload map[string]interface{}
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	allowed := []string{"username", "password", "title", "warp_enabled"}
	for _, key := range allowed {
		if val, ok := payload[key]; ok {
			jsonVal, _ := json.Marshal(val) // Handle null/empty logic
			var s models.Setting
			if database.DB.Where("key = ?", key).Limit(1).Find(&s).RowsAffected == 0 {
				s = models.Setting{Key: key}
			}
			if val == nil || val == "" {
				s.Value = nil
			} else {
				s.Value = models.JSON(jsonVal)
			}
			database.DB.Save(&s)
		}
	}

	c.JSON(http.StatusOK, gin.H{"success": true})
}

func ReloadConfig(c *gin.Context) {
	core := services.NewCoreService()
	core.Refresh()
	core.Start()
	c.JSON(http.StatusOK, gin.H{"success": true})
}

func ResetConfig(c *gin.Context) {
	// Delete settings except letsencrypt
	database.DB.Where("key NOT IN ?", []string{"letsencrypt_domain", "letsencrypt_email", "letsencrypt_updated_at"}).Delete(&models.Setting{})
	// Truncate Users
	database.DB.Exec("DELETE FROM users") // SQLite doesn't have TRUNCATE

	core := services.NewCoreService()
	core.Reset()
	c.JSON(http.StatusOK, gin.H{"success": true})
}

func SetTitle(c *gin.Context) {
	var payload struct {
		Title string `json:"title"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var s models.Setting
	if database.DB.Where("key = ?", "title").Limit(1).Find(&s).RowsAffected == 0 {
		s = models.Setting{Key: "title"}
	}
	val, _ := json.Marshal(payload.Title)
	s.Value = models.JSON(val)
	database.DB.Save(&s)

	c.JSON(http.StatusOK, gin.H{"success": true})
}
