package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"freegfw/database"
	"freegfw/models"
	"freegfw/utils"
	"gopkg.in/yaml.v3"
)

const MaxClashConfigBytes = 256 * 1024

var builtinProxyNames = map[string]bool{
	"DIRECT": true, "REJECT": true, "REJECT-DROP": true, "PASS": true,
	"GLOBAL": true, "COMPATIBILITY": true,
}

func parseClashYAML(content string) (map[string]interface{}, error) {
	if len([]byte(content)) > MaxClashConfigBytes {
		return nil, errors.New("配置文件超过 256 KiB 限制")
	}
	var value interface{}
	if err := yaml.Unmarshal([]byte(content), &value); err != nil {
		return nil, fmt.Errorf("YAML 语法错误: %w", err)
	}
	normalized, err := normalizeYAMLValue(value)
	if err != nil {
		return nil, err
	}
	if normalized == nil {
		return map[string]interface{}{}, nil
	}
	root, ok := normalized.(map[string]interface{})
	if !ok {
		return nil, errors.New("配置根节点必须是对象")
	}
	return root, nil
}

func normalizeYAMLValue(value interface{}) (interface{}, error) {
	switch v := value.(type) {
	case map[string]interface{}:
		result := make(map[string]interface{}, len(v))
		for key, item := range v {
			normalized, err := normalizeYAMLValue(item)
			if err != nil {
				return nil, err
			}
			result[key] = normalized
		}
		return result, nil
	case map[interface{}]interface{}:
		result := make(map[string]interface{}, len(v))
		for key, item := range v {
			keyString, ok := key.(string)
			if !ok {
				return nil, errors.New("配置对象的键必须是字符串")
			}
			normalized, err := normalizeYAMLValue(item)
			if err != nil {
				return nil, err
			}
			result[keyString] = normalized
		}
		return result, nil
	case []interface{}:
		result := make([]interface{}, len(v))
		for i, item := range v {
			normalized, err := normalizeYAMLValue(item)
			if err != nil {
				return nil, err
			}
			result[i] = normalized
		}
		return result, nil
	default:
		return value, nil
	}
}

func cloneMap(value map[string]interface{}) map[string]interface{} {
	data, _ := json.Marshal(value)
	var result map[string]interface{}
	_ = json.Unmarshal(data, &result)
	return result
}

func namedItems(value interface{}, field string) ([]map[string]interface{}, error) {
	var items []interface{}
	switch typed := value.(type) {
	case []interface{}:
		items = typed
	case []map[string]interface{}:
		items = make([]interface{}, len(typed))
		for i := range typed {
			items[i] = typed[i]
		}
	case nil:
		return []map[string]interface{}{}, nil
	default:
		return nil, fmt.Errorf("%s 必须是数组", field)
	}
	result := make([]map[string]interface{}, 0, len(items))
	seen := map[string]bool{}
	for i, item := range items {
		object, ok := item.(map[string]interface{})
		if !ok {
			return nil, fmt.Errorf("%s[%d] 必须是对象", field, i)
		}
		name, _ := object["name"].(string)
		if strings.TrimSpace(name) == "" {
			return nil, fmt.Errorf("%s[%d].name 不能为空", field, i)
		}
		if seen[name] {
			return nil, fmt.Errorf("%s[%d].name 重复: %s", field, i, name)
		}
		seen[name] = true
		result = append(result, object)
	}
	return result, nil
}

func proxyPort(value interface{}) (int, bool) {
	switch port := value.(type) {
	case int:
		return port, true
	case int64:
		return int(port), true
	case uint64:
		return int(port), true
	case float64:
		return int(port), port == float64(int(port))
	case string:
		parsed, err := strconv.Atoi(port)
		return parsed, err == nil
	default:
		return 0, false
	}
}

func validateProxies(proxies []map[string]interface{}) error {
	for i, proxy := range proxies {
		if proxyType, ok := proxy["type"].(string); !ok || strings.TrimSpace(proxyType) == "" {
			return fmt.Errorf("proxies[%d].type 不能为空", i)
		}
		if _, ok := proxy["server"].(string); !ok || strings.TrimSpace(proxy["server"].(string)) == "" {
			return fmt.Errorf("proxies[%d].server 不能为空", i)
		}
		port, ok := proxyPort(proxy["port"])
		if !ok || port < 1 || port > 65535 {
			return fmt.Errorf("proxies[%d].port 必须是 1-65535", i)
		}
		if dialer, exists := proxy["dialer-proxy"]; exists {
			if _, ok := dialer.(string); !ok || strings.TrimSpace(dialer.(string)) == "" {
				return fmt.Errorf("proxies[%d].dialer-proxy 必须是字符串", i)
			}
		}
	}
	return nil
}

func mergeNamedItems(systemValue, userValue interface{}, field string) ([]map[string]interface{}, error) {
	systemItems, err := namedItems(systemValue, field)
	if err != nil {
		return nil, err
	}
	userItems, err := namedItems(userValue, field)
	if err != nil {
		return nil, err
	}
	result := make([]map[string]interface{}, 0, len(systemItems)+len(userItems))
	index := map[string]int{}
	for _, item := range systemItems {
		name := item["name"].(string)
		if _, exists := index[name]; exists {
			return nil, fmt.Errorf("系统 %s 名称冲突: %s", field, name)
		}
		index[name] = len(result)
		result = append(result, item)
	}
	for _, item := range userItems {
		name := item["name"].(string)
		if position, exists := index[name]; exists {
			result[position] = item
		} else {
			index[name] = len(result)
			result = append(result, item)
		}
	}
	return result, nil
}

func validateProxyReferences(config map[string]interface{}) error {
	proxies, err := namedItems(config["proxies"], "proxies")
	if err != nil {
		return err
	}
	if err := validateProxies(proxies); err != nil {
		return err
	}
	names := map[string]bool{}
	dialers := map[string]string{}
	for _, proxy := range proxies {
		name := proxy["name"].(string)
		names[name] = true
		if dialer, ok := proxy["dialer-proxy"].(string); ok && dialer != "" {
			dialers[name] = dialer
		}
	}
	for name, dialer := range dialers {
		if !names[dialer] && !builtinProxyNames[dialer] {
			return fmt.Errorf("代理 %s 的 dialer-proxy 引用不存在: %s", name, dialer)
		}
	}
	state := map[string]int{}
	var visit func(string) error
	visit = func(name string) error {
		if state[name] == 1 {
			return fmt.Errorf("检测到 dialer-proxy 级联循环: %s", name)
		}
		if state[name] == 2 {
			return nil
		}
		state[name] = 1
		if dialer := dialers[name]; dialer != "" && names[dialer] {
			if err := visit(dialer); err != nil {
				return err
			}
		}
		state[name] = 2
		return nil
	}
	for name := range names {
		if err := visit(name); err != nil {
			return err
		}
	}

	groups, err := namedItems(config["proxy-groups"], "proxy-groups")
	if err != nil {
		return err
	}
	groupNames := map[string]bool{}
	for _, group := range groups {
		groupNames[group["name"].(string)] = true
	}
	for i, group := range groups {
		members, ok := group["proxies"].([]interface{})
		if !ok {
			continue
		}
		for j, member := range members {
			memberName, ok := member.(string)
			if !ok || (!names[memberName] && !groupNames[memberName] && !builtinProxyNames[memberName]) {
				return fmt.Errorf("proxy-groups[%d].proxies[%d] 引用不存在: %v", i, j, member)
			}
		}
	}
	return nil
}

func MergeClashConfig(content string, generated map[string]interface{}) (map[string]interface{}, error) {
	userConfig := map[string]interface{}{}
	if strings.TrimSpace(content) != "" {
		parsed, err := parseClashYAML(content)
		if err != nil {
			return nil, err
		}
		userConfig = parsed
	}
	result := cloneMap(generated)
	for key, value := range userConfig {
		switch key {
		case "proxies", "proxy-groups", "rules":
		default:
			result[key] = value
		}
	}
	proxies, err := mergeNamedItems(generated["proxies"], userConfig["proxies"], "proxies")
	if err != nil {
		return nil, err
	}
	if value, exists := userConfig["proxies"]; exists && value == nil {
		return nil, errors.New("proxies 必须是数组")
	}
	groups, err := mergeNamedItems(generated["proxy-groups"], userConfig["proxy-groups"], "proxy-groups")
	if err != nil {
		return nil, err
	}
	if value, exists := userConfig["proxy-groups"]; exists && value == nil {
		return nil, errors.New("proxy-groups 必须是数组")
	}
	result["proxies"] = make([]interface{}, len(proxies))
	for i, item := range proxies {
		result["proxies"].([]interface{})[i] = item
	}
	result["proxy-groups"] = make([]interface{}, len(groups))
	for i, item := range groups {
		result["proxy-groups"].([]interface{})[i] = item
	}
	if rules, exists := userConfig["rules"]; exists {
		if _, ok := rules.([]interface{}); !ok {
			return nil, errors.New("rules 必须是数组")
		}
		result["rules"] = rules
	}
	if err := validateProxyReferences(result); err != nil {
		return nil, err
	}
	return result, nil
}

func RenderClashConfig(config map[string]interface{}) ([]byte, error) {
	data, err := yaml.Marshal(config)
	if err != nil {
		return nil, fmt.Errorf("生成 YAML 失败: %w", err)
	}
	return data, nil
}

func GetUserClashProfile(userID string) (*models.User, error) {
	var user models.User
	if err := database.DB.First(&user, userID).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

func SaveUserClashProfile(userID, content string) error {
	if len([]byte(content)) > MaxClashConfigBytes {
		return errors.New("配置文件超过 256 KiB 限制")
	}
	var user models.User
	if err := database.DB.First(&user, userID).Error; err != nil {
		return err
	}
	user.ClashConfig = models.JSON([]byte(content))
	return database.DB.Save(&user).Error
}

func BuildGeneratedClashConfig(uuid string) (map[string]interface{}, error) {
	var setting models.Setting
	database.DB.Where("key = ?", "server").Limit(1).Find(&setting)
	var local map[string]interface{}
	if len(setting.Value) > 0 {
		if err := json.Unmarshal(setting.Value, &local); err != nil {
			return nil, errors.New("本机服务端配置无效")
		}
	}
	var ipSetting, titleSetting models.Setting
	database.DB.Where("key = ?", "ip").Limit(1).Find(&ipSetting)
	database.DB.Where("key = ?", "title").Limit(1).Find(&titleSetting)
	var ip, title string
	_ = json.Unmarshal(ipSetting.Value, &ip)
	_ = json.Unmarshal(titleSetting.Value, &title)
	if title == "" {
		title = "FreeGFW"
	}
	proxies := []map[string]interface{}{}
	if local != nil {
		if proxy := utils.ToClashProxy(local, ip, fmt.Sprintf("%v", local["listen_port"]), uuid, title); proxy != nil {
			proxies = append(proxies, proxy)
		}
	}
	var links []models.Link
	database.DB.Where("last_sync_status = ?", "success").Find(&links)
	for _, link := range links {
		var remote map[string]interface{}
		if json.Unmarshal(link.Server, &remote) != nil {
			continue
		}
		remoteIP := ""
		if link.IP != nil {
			remoteIP = *link.IP
		}
		remoteTitle := title
		if remoteName, ok := remote["title"].(string); ok && remoteName != "" {
			remoteTitle = remoteName
		} else if remoteIP != "" && remoteIP != ip {
			remoteTitle = fmt.Sprintf("%s (%s)", title, remoteIP)
		}
		if proxy := utils.ToClashProxy(remote, remoteIP, fmt.Sprintf("%v", remote["listen_port"]), uuid, remoteTitle); proxy != nil {
			proxies = append(proxies, proxy)
		}
	}
	return utils.GenClashConfig(proxies), nil
}
