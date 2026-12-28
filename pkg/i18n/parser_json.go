package i18n

import (
	"encoding/json"
	"fmt"
	"strconv"
)

func parseJSON(data []byte) (parsedCatalog, error) {
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return parsedCatalog{}, fmt.Errorf("json catalog: %w", err)
	}
	cat := parsedCatalog{
		messages: make(map[string]message, len(root)),
	}
	flattenJSON("", root, cat.messages)
	return cat, nil
}

func flattenJSON(prefix string, obj map[string]any, dst map[string]message) {
	for k, v := range obj {
		key := k
		if prefix != "" {
			key = prefix + "." + k
		}
		switch val := v.(type) {
		case string:
			dst[key] = compileTemplate(val, nil)
		case map[string]any:
			flattenJSON(key, val, dst)
		case float64:
			dst[key] = message{static: strconv.FormatFloat(val, 'f', -1, 64)}
		case bool:
			dst[key] = message{static: strconv.FormatBool(val)}
		}
	}
}
