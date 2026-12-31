package analyzer

import (
	"fmt"
	"strings"
	"time"

	"network-scanner/analyzer/plugins"
	_ "network-scanner/analyzer/plugins/fritzbox"
)

func meshInfrastructureType(name string) (string, bool) {
	name = strings.ToLower(name)
	if strings.Contains(name, "powerline") || strings.Contains(name, "power-line") {
		return "powerline", true
	}
	if strings.Contains(name, "repeater") {
		return "repeater", true
	}
	return "", false
}

func appendMeshClients(parent *NetworkNode, hosts []*NetworkNode, seenIPs map[string]bool, showOnlyActive bool) {
	for _, client := range hosts {
		if seenIPs[client.IP] || (showOnlyActive && !client.Active) {
			continue
		}
		parent.Children = append(parent.Children, client)
		seenIPs[client.IP] = true
	}
}

func buildIPToParentMap(node *NetworkNode, parentName string, parentIcon string, ipMap map[string]map[string]string) {
	if node == nil {
		return
	}

	icon := ""
	switch node.DeviceType {
	case "router":
		icon = "🌐"
	case "repeater":
		icon = "📡"
	case "powerline":
		icon = "🔌"
	default:
		icon = "💻"
	}

	for _, child := range node.Children {
		if child.DeviceType == "client" {
			ipMap[child.IP] = map[string]string{
				"parent_name": node.Name,
				"parent_icon": icon,
			}
		} else if child.DeviceType == "repeater" || child.DeviceType == "powerline" {
			ipMap[child.IP] = map[string]string{
				"parent_name": node.Name,
				"parent_icon": icon,
			}
			childIcon := "📡"
			if child.DeviceType == "powerline" {
				childIcon = "🔌"
			}
			buildIPToParentMap(child, child.Name, childIcon, ipMap)
		}
	}
}

func enrichDevicesWithMeshInfo(meshTree *NetworkNode) {
	if meshTree == nil {
		return
	}

	ipMap := make(map[string]map[string]string)
	buildIPToParentMap(meshTree, meshTree.Name, "🌐", ipMap)

	for i := range stats.Devices {
		if parentInfo, exists := ipMap[stats.Devices[i].IP]; exists {
			stats.Devices[i].ConnectedVia = parentInfo["parent_name"]
			stats.Devices[i].MeshIcon = parentInfo["parent_icon"]
		} else {
			stats.Devices[i].ConnectedVia = "Unbekannt"
			stats.Devices[i].MeshIcon = "❓"
		}
	}
}

func UpdateMeshTopology(boxIP string) {
	providers := plugins.GetEnabledMeshProviders()
	if len(providers) == 0 {
		stats.Lock()
		stats.MeshTree = nil
		stats.LastMeshUpdate = ""
		for i := range stats.Devices {
			stats.Devices[i].ConnectedVia = "Unbekannt"
			stats.Devices[i].MeshIcon = "❓"
		}
		stats.Unlock()
		return
	}

	for _, provider := range providers {
		providerNode, err := provider.GetTopology(boxIP, true)
		if err != nil {
			fmt.Printf("[Mesh] Fehler beim Abrufen der %s-Topologie: %v\n", provider.ID(), err)
			continue
		}
		if providerNode == nil {
			continue
		}

		meshTree := convertMeshProviderNode(providerNode)
		stats.Lock()
		stats.MeshTree = meshTree
		stats.LastMeshUpdate = time.Now().Format("15:04:05")
		enrichDevicesWithMeshInfo(meshTree)
		stats.Unlock()
		fmt.Println("[Mesh] ✅ Mesh-Topologie aktualisiert")
		return
	}
}

func convertMeshProviderNode(providerNode *plugins.MeshNode) *NetworkNode {
	if providerNode == nil {
		return nil
	}
	node := &NetworkNode{
		Name:         providerNode.Name,
		IP:           providerNode.IP,
		MAC:          providerNode.MAC,
		Manufacturer: providerNode.Manufacturer,
		DeviceType:   providerNode.DeviceType,
		Active:       providerNode.Active,
	}
	for _, child := range providerNode.Children {
		if converted := convertMeshProviderNode(child); converted != nil {
			node.Children = append(node.Children, converted)
		}
	}
	return node
}

func PrintMeshTree(root *NetworkNode) {
	if root == nil {
		fmt.Println("[Mesh] Keine Topologie erkannt")
		return
	}

	printMeshNode(root, "", true, true)
}

func printMeshNode(node *NetworkNode, prefix string, isRoot bool, isLast bool) {
	if node == nil || (!node.Active && !isRoot) {
		return
	}

	if isRoot {
		fmt.Printf("%s%s\n", prefix, node.Name)
		childPrefix := prefix + "    "
		for i, child := range node.Children {
			printMeshNode(child, childPrefix, false, i == len(node.Children)-1)
		}
		return
	}

	connector := "├── "
	if isLast {
		connector = "└── "
	}

	icon := "💻"
	switch node.DeviceType {
	case "router":
		icon = "🌐 [FRITZ!Box]"
	case "repeater":
		icon = "📡 [Repeater]"
	}

	statusText := ""
	if !node.Active {
		statusText = " (inaktiv)"
	}

	if node.DeviceType == "client" {
		fmt.Printf("%s%s %s - %s (%s)%s\n", prefix, connector, node.Name, node.IP, node.MAC, statusText)
		return
	}

	fmt.Printf("%s%s %s %s - %s (%s)%s\n", prefix, connector, icon, node.Name, node.IP, node.MAC, statusText)

	childPrefix := prefix + "│   "
	if isLast {
		childPrefix = prefix + "    "
	}

	for i, child := range node.Children {
		printMeshNode(child, childPrefix, false, i == len(node.Children)-1)
	}
}
