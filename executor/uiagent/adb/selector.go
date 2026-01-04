package adb

import (
	"encoding/xml"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// UINode represents a UI element in the XML hierarchy
type UINode struct {
	XMLName xml.Name
	Text    string   `xml:",chardata"`
	Bounds  string   `xml:"bounds,attr"`
	TextVal string   `xml:"text,attr"`
	ResID   string   `xml:"resource-id,attr"`
	Desc    string   `xml:"content-desc,attr"`
	Class   string   `xml:"class,attr"`
	Nodes   []UINode `xml:"node"`
}

// FindElementBySelector finds an element using selector and returns its bounds center coordinates (0-1).
func FindElementBySelector(selector map[string]interface{}, deviceID string) (x, y float64, err error) {
	selectorType, _ := selector["type"].(string)
	selectorValue, _ := selector["value"].(string)

	// Get page source using uiautomator dump.
	// Some devices don't print XML to stdout when dumping to /dev/tty.
	// Use a fallback that writes to /sdcard/window_dump.xml and cats it back to ensure XML content.
	cmd := buildADBCommand(deviceID, "shell", "sh", "-c", "uiautomator dump /sdcard/window_dump.xml && cat /sdcard/window_dump.xml")
	output, err := cmd.Output()
	if err != nil {
		return 0, 0, fmt.Errorf("uiautomator dump failed: %w", err)
	}

	// Parse XML
	var root UINode
	if err := xml.Unmarshal(output, &root); err != nil {
		// Try to extract XML from output (might have extra text)
		outStr := string(output)
		xmlStart := strings.Index(outStr, "<?xml")
		if xmlStart >= 0 {
			if err := xml.Unmarshal([]byte(outStr[xmlStart:]), &root); err != nil {
				return 0, 0, fmt.Errorf("parse XML failed: %w", err)
			}
		} else {
			// Include a short preview of output in the error to aid debugging
			preview := outStr
			if len(preview) > 200 {
				preview = preview[:200] + "..."
			}
			return 0, 0, fmt.Errorf("no XML found in output: %s", preview)
		}
	}

	// Search for element
	var foundNode *UINode
	switch strings.ToLower(selectorType) {
	case "text":
		foundNode = findNodeByText(&root, selectorValue)
	case "id", "resource-id", "resource_id":
		foundNode = findNodeByResourceID(&root, selectorValue)
	case "description", "content-desc", "content_desc":
		foundNode = findNodeByDescription(&root, selectorValue)
	case "xpath":
		// XPath is complex, for now return error
		return 0, 0, fmt.Errorf("xpath selector not supported in ADB runner, use httprunner instead")
	default:
		return 0, 0, fmt.Errorf("unsupported selector type: %s", selectorType)
	}

	if foundNode == nil {
		return 0, 0, fmt.Errorf("element not found: %s=%s", selectorType, selectorValue)
	}

	// Parse bounds and convert to coordinates
	if foundNode.Bounds == "" {
		return 0, 0, fmt.Errorf("element has no bounds")
	}

	// Parse bounds format: [x1,y1][x2,y2]
	re := regexp.MustCompile(`\[(\d+),(\d+)\]\[(\d+),(\d+)\]`)
	matches := re.FindStringSubmatch(foundNode.Bounds)
	if len(matches) < 5 {
		return 0, 0, fmt.Errorf("invalid bounds format: %s", foundNode.Bounds)
	}

	x1, _ := strconv.Atoi(matches[1])
	y1, _ := strconv.Atoi(matches[2])
	x2, _ := strconv.Atoi(matches[3])
	y2, _ := strconv.Atoi(matches[4])

	// Calculate center point
	centerX := float64(x1+x2) / 2.0
	centerY := float64(y1+y2) / 2.0

	// Get screen size to convert to relative coordinates
	width, height, err := GetScreenSize(deviceID)
	if err != nil {
		return 0, 0, fmt.Errorf("get screen size failed: %w", err)
	}

	// Convert to relative coordinates (0-1)
	relX := centerX / float64(width)
	relY := centerY / float64(height)

	return relX, relY, nil
}

// findNodeByText searches for a node with matching text
func findNodeByText(node *UINode, text string) *UINode {
	if node.TextVal == text || strings.Contains(node.Text, text) {
		return node
	}
	for i := range node.Nodes {
		if found := findNodeByText(&node.Nodes[i], text); found != nil {
			return found
		}
	}
	return nil
}

// findNodeByResourceID searches for a node with matching resource-id
func findNodeByResourceID(node *UINode, resID string) *UINode {
	if node.ResID == resID {
		return node
	}
	for i := range node.Nodes {
		if found := findNodeByResourceID(&node.Nodes[i], resID); found != nil {
			return found
		}
	}
	return nil
}

// findNodeByDescription searches for a node with matching content-desc
func findNodeByDescription(node *UINode, desc string) *UINode {
	if node.Desc == desc {
		return node
	}
	for i := range node.Nodes {
		if found := findNodeByDescription(&node.Nodes[i], desc); found != nil {
			return found
		}
	}
	return nil
}
