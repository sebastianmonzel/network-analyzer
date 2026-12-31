const navigationLinks = document.querySelectorAll('.main-navigation a');
const pageSections = document.querySelectorAll('.page-section');

const meshNodeWidth = 230;
const meshNodeHeight = 82;
const meshNodePositions = new Map();
const collapsedMeshNodes = new Set();
let meshZoom = 1;
let currentMeshTree = null;
let currentMeshUpdated = '';
let currentMeshItems = [];
let meshDrag = null;
let meshInitialPositionSet = false;

function meshNodeKey(node, path) {
    return node.ip || node.mac || `${node.name || 'node'}:${path}`;
}

function meshText(value) {
    return typeof value === 'string' ? value : '';
}

function getMeshNodeKind(node) {
    const type = meshText(node && node.device_type).toLowerCase().trim();
    const name = meshText(node && node.name).toLowerCase();
    if (type === 'router' || type === 'fritzbox' || name.includes('router') || name.includes('fritz!box')) return 'router';
    if (type === 'powerline' || name.includes('powerline') || name.includes('power-line')) return 'powerline';
    if (type === 'repeater' || name.includes('repeater')) return 'repeater';
    return 'device';
}

function getMeshNodePriority(node) {
    const priority = { router: 0, repeater: 1, powerline: 2, device: 3 };
    return priority[getMeshNodeKind(node)];
}

function flattenMeshTree(node, path = '0', depth = 0, parentKey = null, items = []) {
    if (!node) return items;
    function visit(current, currentPath, currentDepth, currentParentKey) {
        const key = meshNodeKey(current, currentPath);
        const item = {
            node: current,
            key,
            parentKey: currentParentKey,
            depth: currentDepth,
            children: []
        };
        items.push(item);
        const children = Array.isArray(current.children) ? [...current.children] : [];
        children.sort((a, b) => getMeshNodePriority(a) - getMeshNodePriority(b));
        children.forEach((child, index) => {
            item.children.push(visit(child, `${currentPath}.${index}`, currentDepth + 1, key));
        });
        return item;
    }
    visit(node, path, depth, parentKey);
    return items;
}

function calculateMeshLayout(root) {
    const positions = new Map();
    const columns = 8;
    const horizontalSpacing = meshNodeWidth + 36;
    const verticalSpacing = meshNodeHeight + 72;
    const dimensions = new Map();
    function measure(item) {
        if (item.children.length === 0) {
            const size = { width: 1, height: 1 };
            dimensions.set(item.key, size);
            return size;
        }

        if (item.children.every(child => child.children.length === 0)) {
            const columnCount = Math.min(columns, item.children.length);
            const rowCount = Math.ceil(item.children.length / columnCount);
            const size = { width: 1 + columnCount, height: rowCount };
            dimensions.set(item.key, size);
            return size;
        }

        const children = item.children.map(measure);
        const size = {
            width: 1 + Math.max(...children.map(child => child.width)),
            height: children.reduce((total, child) => total + child.height, 0) + item.children.length - 1
        };
        dimensions.set(item.key, size);
        return size;
    }

    function place(item, left, top) {
        const size = dimensions.get(item.key);
        positions.set(item.key, {
            x: left,
            y: top + (size.height - 1) * verticalSpacing / 2
        });

        if (item.children.length === 0) return;
        if (item.children.every(child => child.children.length === 0)) {
            const columnCount = Math.min(columns, item.children.length);
            item.children.forEach((child, index) => {
                positions.set(child.key, {
                    x: left + horizontalSpacing + (index % columnCount) * horizontalSpacing,
                    y: top + Math.floor(index / columnCount) * verticalSpacing
                });
            });
            return;
        }

        let childTop = top;
        item.children.forEach(child => {
            const childSize = dimensions.get(child.key);
            place(child, left + horizontalSpacing, childTop);
            childTop += (childSize.height + 1) * verticalSpacing;
        });
    }

    measure(root);
    place(root, 60, 60);
    return positions;
}

function renderMeshGraph() {
    const container = document.getElementById('meshTree');
    const updated = document.getElementById('meshUpdated');
    updated.textContent = currentMeshUpdated ? `Zuletzt aktualisiert: ${currentMeshUpdated}` : '';

    if (!currentMeshTree) {
        container.innerHTML = '<p class="empty-state">Noch keine Mesh-Topologie verfügbar. Prüfe die Verbindung zur FRITZ!Box.</p>';
        return;
    }

    const nodes = flattenMeshTree(currentMeshTree);
    currentMeshItems = nodes;
    const defaultPositions = calculateMeshLayout(nodes[0]);
    nodes.forEach(item => {
        if (!meshNodePositions.has(item.key)) {
            const position = defaultPositions.get(item.key);
            if (!position || !Number.isFinite(position.x) || !Number.isFinite(position.y)) {
                throw new Error(`Keine gültige Startposition für Mesh-Knoten "${item.key}"`);
            }
            meshNodePositions.set(item.key, { x: position.x, y: position.y });
        }
    });

    const visible = new Set();
    function setVisible(item, parentVisible = true) {
        const isVisible = parentVisible;
        if (isVisible) visible.add(item.key);
        item.children.forEach(child => setVisible(child, isVisible && !collapsedMeshNodes.has(item.key)));
    }
    setVisible(nodes[0]);

    const stage = document.createElement('div');
    stage.className = 'mesh-graph-stage';
    const graph = document.createElement('div');
    graph.className = 'mesh-graph';
    graph.style.transform = `scale(${meshZoom})`;

    const edges = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
    edges.classList.add('mesh-edges');
    edges.setAttribute('aria-hidden', 'true');
    nodes.forEach(item => {
        if (!item.parentKey || !visible.has(item.key) || !visible.has(item.parentKey)) return;
        const parentPosition = meshNodePositions.get(item.parentKey);
        const position = meshNodePositions.get(item.key);
        if (!parentPosition || !position ||
            !Number.isFinite(parentPosition.x) || !Number.isFinite(parentPosition.y) ||
            !Number.isFinite(position.x) || !Number.isFinite(position.y)) {
            throw new Error(`Ungültige Position für Mesh-Verbindung zu "${item.key}"`);
        }
        const line = document.createElementNS('http://www.w3.org/2000/svg', 'path');
        line.classList.add('mesh-edge');
        line.dataset.meshChild = item.key;
        const startX = parentPosition.x + meshNodeWidth;
        const startY = parentPosition.y + meshNodeHeight / 2;
        const endX = position.x;
        const endY = position.y + meshNodeHeight / 2;
        const bendX = startX + (endX - startX) / 2;
        line.setAttribute('d', `M ${startX} ${startY} C ${bendX} ${startY}, ${bendX} ${endY}, ${endX} ${endY}`);
        edges.appendChild(line);
    });
    graph.appendChild(edges);

    nodes.forEach(item => {
        const { node, key } = item;
        const position = meshNodePositions.get(key);
        const card = document.createElement('article');
        card.className = `mesh-node-card ${node.active ? 'mesh-node-active' : 'mesh-node-inactive'}`;
        card.dataset.meshKey = key;
        card.style.left = `${position.x}px`;
        card.style.top = `${position.y}px`;
        card.hidden = !visible.has(key);
        card.addEventListener('pointerdown', event => startMeshDrag(event, card));

        const heading = document.createElement('div');
        heading.className = 'mesh-node-heading';
        const kind = getMeshNodeKind(node);
        const icon = kind === 'router' ? '🌐' :
            kind === 'repeater' ? '📡' :
                kind === 'powerline' ? '🔌' : '💻';
        card.classList.add(`mesh-node-${kind}`);
        const name = document.createElement('strong');
        name.textContent = `${icon} ${node.name || 'Unbekanntes Gerät'}`;
        heading.appendChild(name);

        const status = document.createElement('span');
        status.className = 'mesh-node-status';
        status.textContent = node.active ? 'Online' : 'Offline';
        heading.appendChild(status);
        card.appendChild(heading);

        const details = [node.ip, node.mac, node.manufacturer].filter(Boolean);
        if (details.length > 0) {
            const info = document.createElement('span');
            info.className = 'mesh-node-details';
            info.textContent = details.join(' · ');
            card.appendChild(info);
        }

        if (item.children.length > 0) {
            const toggle = document.createElement('button');
            toggle.type = 'button';
            toggle.className = 'mesh-node-toggle';
            const collapsed = collapsedMeshNodes.has(key);
            toggle.textContent = collapsed ? '+' : '−';
            toggle.setAttribute('aria-expanded', String(!collapsed));
            toggle.setAttribute('aria-label', `${collapsed ? 'Untergeräte einblenden' : 'Untergeräte ausblenden'}: ${node.name || 'Gerät'}`);
            toggle.addEventListener('click', () => {
                if (collapsedMeshNodes.has(key)) collapsedMeshNodes.delete(key);
                else collapsedMeshNodes.add(key);
                renderMeshGraph();
            });
            card.appendChild(toggle);
        }
        graph.appendChild(card);
    });
    stage.appendChild(graph);
    container.replaceChildren(stage);
    updateMeshGraphPositions(graph);
    if (!meshInitialPositionSet) {
        const rootPosition = meshNodePositions.get(nodes[0].key);
        container.scrollTop = Math.max(0, rootPosition.y - container.clientHeight / 2 + meshNodeHeight / 2);
        meshInitialPositionSet = true;
    }
}

function startMeshDrag(event, card) {
    if (event.button !== 0 || event.target.closest('button')) return;
    const graph = card.closest('.mesh-graph');
    const key = card.dataset.meshKey;
    meshDrag = {
        graph,
        pointerId: event.pointerId,
        startX: event.clientX,
        startY: event.clientY,
        card,
        key,
        position: { ...meshNodePositions.get(key) }
    };
    card.classList.add('mesh-node-dragging');
    event.preventDefault();
}

window.addEventListener('pointermove', event => {
    if (!meshDrag || event.pointerId !== meshDrag.pointerId) return;
    const dx = (event.clientX - meshDrag.startX) / meshZoom;
    const dy = (event.clientY - meshDrag.startY) / meshZoom;
    meshNodePositions.set(meshDrag.key, {
        x: Math.max(0, meshDrag.position.x + dx),
        y: Math.max(0, meshDrag.position.y + dy)
    });
    updateMeshGraphPositions(meshDrag.graph);
});

function finishMeshDrag(event) {
    if (!meshDrag || event.pointerId !== meshDrag.pointerId) return;
    meshDrag.card.classList.remove('mesh-node-dragging');
    meshDrag = null;
}

window.addEventListener('pointerup', finishMeshDrag);
window.addEventListener('pointercancel', finishMeshDrag);

function updateMeshGraphPositions(graph) {
    if (!graph) return;
    const nodes = currentMeshItems;
    const cards = new Map(
        Array.from(graph.querySelectorAll('.mesh-node-card'), card => [card.dataset.meshKey, card])
    );
    const maxX = Math.max(800, ...nodes.map(item => meshNodePositions.get(item.key).x + meshNodeWidth + 60));
    const maxY = Math.max(260, ...nodes.map(item => meshNodePositions.get(item.key).y + meshNodeHeight + 60));
    graph.style.width = `${maxX}px`;
    graph.style.height = `${maxY}px`;
    graph.style.transform = `scale(${meshZoom})`;
    const stage = graph.parentElement;
    stage.style.width = `${maxX * meshZoom}px`;
    stage.style.height = `${maxY * meshZoom}px`;

    const svg = graph.querySelector('.mesh-edges');
    svg.setAttribute('width', String(maxX));
    svg.setAttribute('height', String(maxY));
    graph.querySelectorAll('.mesh-node-card').forEach(card => {
        const position = meshNodePositions.get(card.dataset.meshKey);
        card.style.left = `${position.x}px`;
        card.style.top = `${position.y}px`;
    });
    graph.querySelectorAll('.mesh-edge').forEach(edge => {
        const child = nodes.find(item => item.key === edge.dataset.meshChild);
        if (!child) return;
        const parentCard = cards.get(child.parentKey);
        const childCard = cards.get(child.key);
        edge.hidden = !parentCard || !childCard || parentCard.hidden || childCard.hidden;
        if (edge.hidden) return;
        const parentPosition = meshNodePositions.get(child.parentKey);
        const position = meshNodePositions.get(child.key);
        const startX = parentPosition.x + meshNodeWidth;
        const startY = parentPosition.y + meshNodeHeight / 2;
        const endX = position.x;
        const endY = position.y + meshNodeHeight / 2;
        const bendX = startX + (endX - startX) / 2;
        edge.setAttribute('d', `M ${startX} ${startY} C ${bendX} ${startY}, ${bendX} ${endY}, ${endX} ${endY}`);
    });
}

function setMeshZoom(nextZoom) {
    meshZoom = Math.min(2.5, Math.max(0.5, Math.round(nextZoom * 10) / 10));
    const level = document.getElementById('meshZoomLevel');
    level.textContent = `${Math.round(meshZoom * 100)} %`;
    const graph = document.querySelector('#meshTree .mesh-graph');
    if (graph) updateMeshGraphPositions(graph);
}

document.getElementById('meshZoomIn').addEventListener('click', () => setMeshZoom(meshZoom + 0.1));
document.getElementById('meshZoomOut').addEventListener('click', () => setMeshZoom(meshZoom - 0.1));
document.getElementById('meshZoomReset').addEventListener('click', () => setMeshZoom(1));
document.getElementById('meshTree').addEventListener('wheel', event => {
    if (!event.ctrlKey || !currentMeshTree) return;
    event.preventDefault();
    setMeshZoom(meshZoom + (event.deltaY < 0 ? 0.1 : -0.1));
}, { passive: false });

const meshVisualization = document.getElementById('meshVisualization');
const meshFullscreenToggle = document.getElementById('meshFullscreenToggle');
const meshFullscreenMessage = document.getElementById('meshFullscreenMessage');

meshFullscreenToggle.addEventListener('click', async () => {
    meshFullscreenMessage.textContent = '';
    try {
        if (document.fullscreenElement === meshVisualization) {
            await document.exitFullscreen();
        } else {
            await meshVisualization.requestFullscreen();
        }
    } catch (error) {
        console.error('Vollbildmodus konnte nicht umgeschaltet werden:', error);
        meshFullscreenMessage.textContent = 'Der Vollbildmodus konnte nicht gestartet werden. Bitte prüfe die Browserberechtigung.';
    }
});

document.addEventListener('fullscreenchange', () => {
    const isFullscreen = document.fullscreenElement === meshVisualization;
    meshFullscreenToggle.textContent = isFullscreen ? 'Vollbild verlassen' : 'Vollbild öffnen';
    meshFullscreenToggle.setAttribute('aria-pressed', String(isFullscreen));
});

function updateMeshView(meshTree, lastUpdated) {
    currentMeshTree = meshTree;
    currentMeshUpdated = lastUpdated || '';
    renderMeshGraph();
}

function findMeshPath(node, targetIP) {
    if (!node || !targetIP) {
        return null;
    }
    if (node.ip === targetIP) {
        return [node];
    }

    for (const child of node.children || []) {
        const childPath = findMeshPath(child, targetIP);
        if (childPath) {
            return [node, ...childPath];
        }
    }
    return null;
}

function appendAgentMeshPath(tableBody, agent, meshTree) {
    const row = tableBody.insertRow();
    row.className = 'agent-mesh-path-row';
    const cell = row.insertCell();
    cell.colSpan = 12;

    const label = document.createElement('strong');
    label.textContent = 'Mesh-Pfad: ';
    cell.appendChild(label);

    const path = findMeshPath(meshTree, agent.ip);
    if (!path) {
        const unavailable = document.createElement('span');
        unavailable.className = 'agent-mesh-path-unavailable';
        unavailable.textContent = meshTree
            ? 'Für diese Agent-IP nicht in der Mesh-Topologie gefunden'
            : 'Mesh-Topologie nicht verfügbar';
        cell.appendChild(unavailable);
        return;
    }

    path.forEach((node, index) => {
        if (index > 0) {
            const separator = document.createElement('span');
            separator.className = 'agent-mesh-path-separator';
            separator.setAttribute('aria-hidden', 'true');
            separator.textContent = '›';
            cell.appendChild(separator);
        }

        const entry = document.createElement('span');
        entry.className = 'agent-mesh-path-node';
        const kind = getMeshNodeKind(node);
        const icon = kind === 'router' ? '🌐' :
            kind === 'repeater' ? '📡' :
                kind === 'powerline' ? '🔌' : '💻';
        entry.textContent = `${icon} ${node.name || node.ip || 'Unbekannter Knoten'}`;
        cell.appendChild(entry);
    });
}

function formatMilliseconds(value) {
    const number = Number(value);
    return Number.isFinite(number) && number > 0 ? `${number.toFixed(1)} ms` : 'Keine Messung';
}

const measurementFreshnessLimitMs = 90 * 1000;

function getMeasurementFreshness(timestamp) {
    const measuredAt = Date.parse(timestamp || '');
    if (!Number.isFinite(measuredAt)) {
        return { known: false, fresh: false, ageMs: null };
    }
    const ageMs = Math.max(0, Date.now() - measuredAt);
    return { known: true, fresh: ageMs <= measurementFreshnessLimitMs, ageMs };
}

function formatMeasurementAge(timestamp) {
    const freshness = getMeasurementFreshness(timestamp);
    if (!freshness.known) {
        return 'Alter unbekannt';
    }
    const seconds = Math.floor(freshness.ageMs / 1000);
    if (seconds < 60) {
        return `vor ${seconds} s`;
    }
    const minutes = Math.floor(seconds / 60);
    if (minutes < 60) {
        return `vor ${minutes} min`;
    }
    return `vor ${Math.floor(minutes / 60)} h`;
}

function formatMeasurementValue(value, metric, timestamp, latestProbeSuccesses) {
    const freshness = getMeasurementFreshness(timestamp);
    const number = Number(value);
    const valid = Number.isFinite(number) && (number > 0 || (metric === 'jitter' && number === 0));
    if (!valid || !timestamp) {
        return { text: 'Keine aktuelle Messung', available: false };
    }
    const reading = `${number.toFixed(1)} ms`;
    if (!freshness.fresh) {
        return { text: `${reading} (veraltet)`, available: false };
    }
    if (Number.isFinite(Number(latestProbeSuccesses)) && Number(latestProbeSuccesses) === 0) {
        return { text: `${reading} (letzte Prüfung ohne Erfolg)`, available: false };
    }
    return { text: reading, available: true };
}

function formatProbeSuccesses(successes, attempts) {
    const successful = Number(successes);
    const total = Number(attempts);
    if (!Number.isFinite(successful) || !Number.isFinite(total) || total <= 0) {
        return 'Keine Versuche';
    }
    return `${successful}/${total} (${Math.round(successful / total * 100)} %)`;
}

function getPacketLossPercent(successes, attempts) {
    const successful = Number(successes);
    const total = Number(attempts);
    if (!Number.isFinite(successful) || !Number.isFinite(total) || total <= 0) {
        return null;
    }
    return Math.min(100, Math.max(0, (total - successful) / total * 100));
}

function formatPacketLoss(successes, attempts) {
    const loss = getPacketLossPercent(successes, attempts);
    return loss === null ? 'Keine Versuche' : `${loss.toFixed(0)} %`;
}

const agentDiagnosticHistory = new Map();
const agentDiagnosticAlerts = new Map();
const maxDiagnosticSamples = 60;
const diagnosticHighLatencyMs = 100;
const diagnosticPacketLossPercent = 20;
const diagnosticAlertAfterChecks = 3;

function recordAgentDiagnosticSamples(agents) {
    Object.values(agents).forEach(agent => {
        if (!agent.ip || !agent.last_checked_at) return;
        const samples = agentDiagnosticHistory.get(agent.ip) || {
            hostname: agent.hostname || agent.ip,
            lastCheckedAt: '',
            values: []
        };
        if (samples.lastCheckedAt === agent.last_checked_at) return;

        samples.hostname = agent.hostname || agent.ip;
        samples.lastCheckedAt = agent.last_checked_at;
        const successful = Number(agent.probe_successes) > 0;
        const latency = Number(agent.latency_ms);
        const jitter = Number(agent.jitter_ms);
        const rssi = Number(agent.wifi_rssi_dbm);
        samples.values.push({
            time: Date.parse(agent.last_checked_at),
            label: new Date(agent.last_checked_at).toLocaleTimeString(),
            latency: successful && Number.isFinite(latency) ? latency : null,
            jitter: successful && Number.isFinite(jitter) ? jitter : null,
            rssi: Number.isFinite(rssi) && rssi < 0 ? rssi : null
        });
        if (samples.values.length > maxDiagnosticSamples) samples.values.shift();
        agentDiagnosticHistory.set(agent.ip, samples);
    });
}

function updateNetworkStructureTips(recommendations) {
    const list = document.getElementById('networkStructureTips');
    if (!list) return;

    list.replaceChildren();
    if (!Array.isArray(recommendations) || recommendations.length === 0) {
        const item = document.createElement('li');
        item.className = 'network-tip-info';
        item.textContent = 'Noch keine Empfehlungen verfügbar.';
        list.appendChild(item);
        return;
    }

    recommendations.forEach(recommendation => {
        const item = document.createElement('li');
        const severity = ['success', 'info', 'warning', 'critical'].includes(recommendation.severity)
            ? recommendation.severity : 'info';
        item.className = `network-tip-${severity}`;

        const title = document.createElement('strong');
        title.textContent = recommendation.title;
        item.appendChild(title);

        const description = document.createElement('span');
        description.className = 'network-tip-description';
        description.textContent = recommendation.description;
        item.appendChild(description);

        if (recommendation.action) {
            const action = document.createElement('span');
            action.className = 'network-tip-action';
            action.textContent = `Empfohlene Maßnahme: ${recommendation.action}`;
            item.appendChild(action);
        }
        list.appendChild(item);
    });
}

function updateNetworkAlerts(agents) {
    const alerts = [];
    Object.values(agents).forEach(agent => {
        if (!agent.ip || !agent.last_checked_at) return;
        const previous = agentDiagnosticAlerts.get(agent.ip) || {
            lastCheckedAt: '',
            highLatencyStreak: 0,
            packetLossStreak: 0
        };
        if (previous.lastCheckedAt !== agent.last_checked_at) {
            const previousTime = Date.parse(previous.lastCheckedAt);
            const checkedAt = Date.parse(agent.last_checked_at);
            if (Number.isFinite(previousTime) && Number.isFinite(checkedAt) && checkedAt - previousTime > measurementFreshnessLimitMs) {
                previous.highLatencyStreak = 0;
                previous.packetLossStreak = 0;
            }
            const loss = getPacketLossPercent(agent.probe_successes, agent.probe_attempts);
            const hasLatency = Number(agent.probe_successes) > 0 && Number.isFinite(Number(agent.latency_ms));
            previous.highLatencyStreak = hasLatency && Number(agent.latency_ms) > diagnosticHighLatencyMs
                ? previous.highLatencyStreak + 1 : 0;
            previous.packetLossStreak = loss !== null && loss >= diagnosticPacketLossPercent
                ? previous.packetLossStreak + 1 : 0;
            previous.lastCheckedAt = agent.last_checked_at;
            agentDiagnosticAlerts.set(agent.ip, previous);
        }

        if (!getMeasurementFreshness(agent.last_checked_at).fresh) return;
        const identity = agent.hostname || agent.ip;
        if (previous.highLatencyStreak >= diagnosticAlertAfterChecks) {
            alerts.push({
                level: 'warning',
                text: `${identity}: Latenz über ${diagnosticHighLatencyMs} ms in ${previous.highLatencyStreak} aufeinanderfolgenden Prüfungen.`
            });
        }
        if (previous.packetLossStreak >= diagnosticAlertAfterChecks) {
            const loss = getPacketLossPercent(agent.probe_successes, agent.probe_attempts);
            alerts.push({
                level: loss === 100 ? 'critical' : 'warning',
                text: `${identity}: ${formatPacketLoss(agent.probe_successes, agent.probe_attempts)} Paketverlust in ${previous.packetLossStreak} aufeinanderfolgenden Prüfungen.`
            });
        }
    });

    const list = document.getElementById('networkAlerts');
    list.replaceChildren();
    if (alerts.length === 0) {
        const item = document.createElement('li');
        item.className = 'network-alert-clear';
        item.textContent = Object.keys(agents).length
            ? 'Keine anhaltenden Auffälligkeiten bei den Agentenmessungen.'
            : 'Noch keine Agentenmessungen verfügbar.';
        list.appendChild(item);
        return;
    }
    alerts.forEach(alert => {
        const item = document.createElement('li');
        item.className = `network-alert-${alert.level}`;
        item.textContent = alert.text;
        list.appendChild(item);
    });
}

function updateDiagnosticChart() {
    const select = document.getElementById('diagnosticAgentSelect');
    const selectedIP = select.value;
    const agents = [...agentDiagnosticHistory.entries()]
        .sort(([, left], [, right]) => left.hostname.localeCompare(right.hostname));
    select.replaceChildren();
    agents.forEach(([ip, samples]) => {
        const option = document.createElement('option');
        option.value = ip;
        option.textContent = `${samples.hostname} (${ip})`;
        select.appendChild(option);
    });
    if (agents.length === 0) {
        const option = document.createElement('option');
        option.value = '';
        option.textContent = 'Warte auf Agenten...';
        select.appendChild(option);
    } else {
        select.value = agents.some(([ip]) => ip === selectedIP) ? selectedIP : agents[0][0];
    }

    const samples = agentDiagnosticHistory.get(select.value)?.values || [];
    diagnosticChart.data.labels = samples.map(sample => sample.label);
    diagnosticChart.data.datasets[0].data = samples.map(sample => sample.latency);
    diagnosticChart.data.datasets[1].data = samples.map(sample => sample.jitter);
    diagnosticChart.data.datasets[2].data = samples.map(sample => sample.rssi);
    diagnosticChart.update('none');
}

function getMetricQuality(metric, value, available = true) {
    const number = typeof value === 'number' ? value : Number.parseFloat(value);
    if (!available || !Number.isFinite(number)) {
        return { label: 'Keine Messung', level: 'unavailable' };
    }

    if (metric === 'wifi') {
        if (number >= -60) return { label: 'Gut', level: 'good' };
        if (number >= -70) return { label: 'Mittel', level: 'medium' };
        if (number >= -80) return { label: 'Schwach', level: 'weak' };
        return { label: 'Schlecht', level: 'poor' };
    }
    if (metric === 'latency') {
        if (number <= 50) return { label: 'Gut', level: 'good' };
        if (number <= 100) return { label: 'Mittel', level: 'medium' };
        return { label: 'Schlecht', level: 'poor' };
    }
    if (metric === 'jitter') {
        if (number <= 10) return { label: 'Gut', level: 'good' };
        if (number <= 30) return { label: 'Mittel', level: 'medium' };
        return { label: 'Schlecht', level: 'poor' };
    }
    return { label: 'Keine Einschätzung', level: 'unavailable' };
}

function getMetricGuidance(metric) {
    if (metric === 'latency') return 'Latenz: gut bis 50 ms, mittel bis 100 ms, darüber schlecht';
    if (metric === 'jitter') return 'Jitter: gut bis 10 ms, mittel bis 30 ms, darüber schlecht';
    if (metric === 'wifi') return 'WLAN-RSSI: gut ab -60 dBm, mittel ab -70 dBm, schwach ab -80 dBm, darunter schlecht';
    return '';
}

function createQualityDisplay(value, metric, available = true) {
    const display = document.createElement('span');
    display.className = 'quality-display';

    const reading = document.createElement('span');
    reading.className = 'quality-reading';
    reading.textContent = value;
    display.appendChild(reading);

    const quality = getMetricQuality(metric, value, available);
    const indicator = document.createElement('span');
    indicator.className = `quality-indicator quality-${quality.level}`;
    indicator.textContent = quality.label === 'Gut' ? '● Gut' :
        quality.label === 'Mittel' ? '● Mittel' :
        quality.label === 'Schwach' ? '● Schwach' :
        quality.label === 'Schlecht' ? '● Schlecht' : '● Keine Messung';
    indicator.setAttribute('aria-label', `Güte: ${quality.label}`);
    indicator.title = getMetricGuidance(metric);
    display.appendChild(indicator);
    return display;
}

function createWifiSignalDisplay(value, available = true, fallback = 'Keine WLAN-Messung') {
    const signal = document.createElement('span');
    signal.className = 'wifi-signal-display';

    const reading = document.createElement('span');
    reading.className = 'wifi-signal-reading';
    const rssi = Number.parseFloat(value);
    const hasSignal = Number.isFinite(rssi) && rssi < 0;
    if (!hasSignal) {
        signal.classList.add('wifi-signal-unavailable');
        reading.textContent = fallback;
        signal.append(reading);
        signal.setAttribute('aria-label', fallback);
        return signal;
    }

    const quality = getMetricQuality('wifi', rssi);
    const stale = !available;
    signal.classList.add(`wifi-signal-${quality.level}`);
    if (stale) signal.classList.add('wifi-signal-stale');

    const bars = document.createElement('span');
    bars.className = 'wifi-signal-bars';
    bars.setAttribute('aria-hidden', 'true');
    const activeBars = rssi >= -60 ? 4 : rssi >= -70 ? 3 : rssi >= -80 ? 2 : 1;
    for (let index = 1; index <= 4; index++) {
        const bar = document.createElement('span');
        bar.className = 'wifi-signal-bar';
        if (index <= activeBars) bar.classList.add('wifi-signal-bar-active');
        bars.appendChild(bar);
    }

    reading.textContent = `${rssi} dBm${stale ? ' · Veraltet' : ''}`;
    signal.append(bars, reading);
    signal.setAttribute('aria-label', `WLAN-Signal ${rssi} dBm, ${stale ? 'veraltet' : quality.label}`);
    signal.title = getMetricGuidance('wifi');
    return signal;
}

function setQualityDisplay(element, value, metric, available = true) {
    element.replaceChildren(createQualityDisplay(value, metric, available));
}

const accessPointMetricHistory = new Map();
const maxAccessPointHistorySamples = 60;

function appendMetricSample(accessPoint, metric, value) {
    const key = `${accessPoint}:${metric}`;
    if (!accessPointMetricHistory.has(key)) {
        accessPointMetricHistory.set(key, []);
    }
    const samples = accessPointMetricHistory.get(key);
    if (samples.length > 0 && Object.is(samples[samples.length - 1], value)) {
        return;
    }
    samples.push(value);
    if (samples.length > maxAccessPointHistorySamples) {
        samples.shift();
    }
}

function recordMissingAccessPointSamples(groups) {
    const accessPoints = new Set(
        [...accessPointMetricHistory.keys()].map(key => key.slice(0, key.lastIndexOf(':')))
    );
    accessPoints.forEach(accessPoint => {
        if (groups.has(accessPoint)) {
            return;
        }
        appendMetricSample(accessPoint, 'latency', null);
        appendMetricSample(accessPoint, 'jitter', null);
        if (['latency', 'jitter'].every(metric =>
            (accessPointMetricHistory.get(`${accessPoint}:${metric}`) || []).every(value => value === null)
        )) {
            accessPointMetricHistory.delete(`${accessPoint}:latency`);
            accessPointMetricHistory.delete(`${accessPoint}:jitter`);
        }
    });
}

function createMetricSparkline(metric, samples) {
    const svgNamespace = 'http://www.w3.org/2000/svg';
    const width = 120;
    const height = 30;
    const padding = 3;
    const scaleMaximum = metric === 'latency' ? 200 : 50;
    const thresholds = metric === 'latency'
        ? [{ value: 50, level: 'good' }, { value: 100, level: 'medium' }]
        : [{ value: 10, level: 'good' }, { value: 30, level: 'medium' }];
    const plotHeight = height - padding * 2;
    const svg = document.createElementNS(svgNamespace, 'svg');
    svg.setAttribute('viewBox', `0 0 ${width} ${height}`);
    svg.setAttribute('role', 'img');
    svg.classList.add('metric-sparkline');
    svg.setAttribute('aria-label', `${metric === 'latency' ? 'Latenz' : 'Jitter'}-Verlauf der letzten bis zu 60 Wertänderungen`);

    const values = samples.filter(value => Number.isFinite(value));
    const quality = values.length ? getMetricQuality(metric, values[values.length - 1]) : { level: 'unavailable' };
    svg.classList.add(`sparkline-${quality.level}`);

    const title = document.createElementNS(svgNamespace, 'title');
    title.textContent = values.length
        ? `${values.length} unterschiedliche Messwerte; feste Skala 0–${scaleMaximum} ms. Grenzen: gut bis ${thresholds[0].value} ms, mittel bis ${thresholds[1].value} ms, darüber schlecht`
        : 'Noch keine Messpunkte';
    svg.appendChild(title);

    const baseline = document.createElementNS(svgNamespace, 'line');
    baseline.setAttribute('x1', padding);
    baseline.setAttribute('x2', width - padding);
    baseline.setAttribute('y1', height - padding);
    baseline.setAttribute('y2', height - padding);
    baseline.classList.add('sparkline-baseline');
    svg.appendChild(baseline);

    thresholds.forEach(threshold => {
        const marker = document.createElementNS(svgNamespace, 'line');
        const markerY = height - padding - threshold.value / scaleMaximum * plotHeight;
        marker.setAttribute('x1', padding);
        marker.setAttribute('x2', width - padding);
        marker.setAttribute('y1', markerY.toFixed(1));
        marker.setAttribute('y2', markerY.toFixed(1));
        marker.classList.add('sparkline-threshold', `sparkline-threshold-${threshold.level}`);
        svg.appendChild(marker);
    });

    if (values.length === 0) {
        return svg;
    }

    const points = samples.map((value, index) => {
        if (!Number.isFinite(value)) {
            return null;
        }
        const x = samples.length <= 1 ? width / 2 : padding + index * (width - 2 * padding) / (samples.length - 1);
        const boundedValue = Math.min(Math.max(value, 0), scaleMaximum);
        const y = height - padding - boundedValue / scaleMaximum * plotHeight;
        return `${x.toFixed(1)},${y.toFixed(1)}`;
    });

    let segment = [];
    const pathData = [];
    points.forEach(point => {
        if (point === null) {
            if (segment.length) {
                pathData.push(`M ${segment.join(' L ')}`);
                segment = [];
            }
        } else {
            segment.push(point);
        }
    });
    if (segment.length) {
        pathData.push(`M ${segment.join(' L ')}`);
    }

    const path = document.createElementNS(svgNamespace, 'path');
    path.setAttribute('d', pathData.join(' '));
    path.setAttribute('fill', 'none');
    path.setAttribute('stroke', 'currentColor');
    path.setAttribute('stroke-width', '2');
    path.setAttribute('stroke-linecap', 'round');
    path.setAttribute('stroke-linejoin', 'round');
    svg.appendChild(path);

    points.forEach(point => {
        if (point === null) {
            return;
        }
        const [cx, cy] = point.split(',');
        const marker = document.createElementNS(svgNamespace, 'circle');
        marker.setAttribute('cx', cx);
        marker.setAttribute('cy', cy);
        marker.setAttribute('r', '1.5');
        marker.setAttribute('fill', 'currentColor');
        svg.appendChild(marker);
    });
    return svg;
}

function updateDeviceAccessPointTable(devices) {
    const table = document.getElementById('deviceAccessPointTable');
    table.replaceChildren();

    const groups = new Map();
    devices.forEach(device => {
        if ((device.status || '').startsWith('Fehlt')) {
            return;
        }

        const accessPoint = device.connected_via || device.connectedVia || 'Unbekannt';
        if (!groups.has(accessPoint)) {
            groups.set(accessPoint, {
                icon: device.mesh_icon || '❓',
                deviceCount: 0,
                deviceNames: [],
                latencies: [],
                jitters: []
            });
        }

        const group = groups.get(accessPoint);
        group.deviceCount++;
        group.deviceNames.push(device.hostname || device.ip || 'Unbekanntes Gerät');
        const latency = Number(device.latency_ms);
        if (Number.isFinite(latency) && latency >= 0) {
            group.latencies.push(latency);
            const jitter = Number(device.jitter_ms);
            if (Number.isFinite(jitter) && jitter >= 0) {
                group.jitters.push(jitter);
            }
        }
    });

    if (groups.size === 0) {
        recordMissingAccessPointSamples(groups);
        const row = table.insertRow();
        const cell = row.insertCell();
        cell.colSpan = 4;
        cell.className = 'empty-state';
        cell.textContent = 'Keine online erkannten Geräte für eine Aggregation vorhanden.';
        return;
    }

    recordMissingAccessPointSamples(groups);

    [...groups.entries()]
        .sort(([left], [right]) => left.localeCompare(right))
        .forEach(([accessPoint, group]) => {
            const row = table.insertRow();
            row.insertCell().textContent = `${group.icon} ${accessPoint}`;
            const deviceCell = row.insertCell();
            const count = document.createElement('span');
            count.className = 'access-point-device-count';
            count.textContent = group.deviceCount;
            const names = document.createElement('small');
            names.className = 'access-point-device-names';
            names.textContent = group.deviceNames.join(', ');
            deviceCell.append(count, names);

            const averageLatency = group.latencies.length
                ? group.latencies.reduce((sum, value) => sum + value, 0) / group.latencies.length
                : null;
            const averageJitter = group.jitters.length
                ? group.jitters.reduce((sum, value) => sum + value, 0) / group.jitters.length
                : null;
            appendMetricSample(accessPoint, 'latency', averageLatency);
            appendMetricSample(accessPoint, 'jitter', averageJitter);

            const latencyMetric = document.createElement('div');
            latencyMetric.className = 'aggregated-metric';
            latencyMetric.appendChild(createQualityDisplay(
                averageLatency === null ? 'Keine Messung' : `${averageLatency.toFixed(1)} ms`,
                'latency',
                averageLatency !== null
            ));
            latencyMetric.appendChild(createMetricSparkline('latency', accessPointMetricHistory.get(`${accessPoint}:latency`) || []));
            row.insertCell().appendChild(latencyMetric);

            const jitterMetric = document.createElement('div');
            jitterMetric.className = 'aggregated-metric';
            jitterMetric.appendChild(createQualityDisplay(
                averageJitter === null ? 'Keine Messung' : `${averageJitter.toFixed(1)} ms`,
                'jitter',
                averageJitter !== null
            ));
            jitterMetric.appendChild(createMetricSparkline('jitter', accessPointMetricHistory.get(`${accessPoint}:jitter`) || []));
            row.insertCell().appendChild(jitterMetric);
        });
}

function updateInternetView(data, agents) {
    const serverLatency = Number(data.current_wan_latency);
    const serverJitter = Number(data.current_wan_jitter);
    const serverLatencyDisplay = formatMeasurementValue(serverLatency, 'latency', data.wan_last_measurement_at, data.wan_probe_successes);
    const serverJitterDisplay = formatMeasurementValue(serverJitter, 'jitter', data.wan_last_measurement_at, data.wan_probe_successes);
    setQualityDisplay(document.getElementById('serverLatency'), serverLatencyDisplay.text, 'latency', serverLatencyDisplay.available);
    setQualityDisplay(
        document.getElementById('serverJitter'),
        serverJitterDisplay.text,
        'jitter',
        serverJitterDisplay.available
    );
    const speedMeasurementAvailable = Boolean(data.wan_speed_last_measurement_at);
    document.getElementById('serverDownloadSpeed').textContent = speedMeasurementAvailable && Number(data.wan_download_mbps) > 0
        ? `${Number(data.wan_download_mbps).toFixed(1)} Mbit/s`
        : 'Keine Messung';
    document.getElementById('serverUploadSpeed').textContent = speedMeasurementAvailable && Number(data.wan_upload_mbps) > 0
        ? `${Number(data.wan_upload_mbps).toFixed(1)} Mbit/s`
        : 'Keine Messung';
    document.getElementById('wanSuccessRate').textContent = formatProbeSuccesses(data.wan_probe_successes, data.wan_probe_attempts);
    document.getElementById('wanPacketLoss').textContent = formatPacketLoss(data.wan_probe_successes, data.wan_probe_attempts);
    document.getElementById('wanMeasurementAge').textContent = formatMeasurementAge(data.wan_last_measurement_at);
    document.getElementById('wanLastCheckAge').textContent = formatMeasurementAge(data.wan_last_checked_at);
    document.getElementById('wanSpeedMeasurementAge').textContent = formatMeasurementAge(data.wan_speed_last_measurement_at);

    const agentEntries = Object.values(agents);
    const measuredAgents = agentEntries.filter(agent =>
        Number(agent.latency_ms) > 0 &&
        Number(agent.probe_successes) > 0 &&
        getMeasurementFreshness(agent.last_measurement_at).fresh
    );
    const averageLatency = measuredAgents.reduce((sum, agent) => sum + Number(agent.latency_ms), 0) / (measuredAgents.length || 1);
    const averageJitter = measuredAgents.reduce((sum, agent) => sum + (Number(agent.jitter_ms) || 0), 0) / (measuredAgents.length || 1);
    setQualityDisplay(
        document.getElementById('agentLatency'),
        measuredAgents.length ? `${averageLatency.toFixed(1)} ms` : 'Keine Messung',
        'latency',
        measuredAgents.length > 0
    );
    setQualityDisplay(
        document.getElementById('agentJitter'),
        measuredAgents.length ? `${averageJitter.toFixed(1)} ms` : 'Keine Messung',
        'jitter',
        measuredAgents.length > 0
    );
    document.getElementById('agentMeasurements').textContent = measuredAgents.length;
    document.getElementById('agentMeasurementsTotal').textContent = agentEntries.length;

    const table = document.getElementById('internetAgentTable');
    table.replaceChildren();
    if (agentEntries.length === 0) {
        const row = table.insertRow();
        const cell = row.insertCell();
        cell.colSpan = 10;
        cell.className = 'empty-state';
        cell.textContent = 'Noch keine Agenten verbunden.';
        return;
    }

    agentEntries
        .sort((a, b) => (Number(a.latency_ms) || Infinity) - (Number(b.latency_ms) || Infinity))
        .forEach(agent => {
            const row = table.insertRow();
            [
                agent.hostname || 'Unbekannter Agent',
                agent.ip || '–',
                agent.repeater_name || agent.access_point || 'LAN / Unbekannt'
            ].forEach(value => row.insertCell().textContent = value);
            const latencyMeasurement = formatMeasurementValue(agent.latency_ms, 'latency', agent.last_measurement_at, agent.probe_successes);
            row.insertCell().appendChild(createQualityDisplay(latencyMeasurement.text, 'latency', latencyMeasurement.available));
            const jitterMeasurement = formatMeasurementValue(agent.jitter_ms, 'jitter', agent.last_measurement_at, agent.probe_successes);
            row.insertCell().appendChild(createQualityDisplay(jitterMeasurement.text, 'jitter', jitterMeasurement.available));
            const packetLoss = getPacketLossPercent(agent.probe_successes, agent.probe_attempts);
            const packetLossCell = row.insertCell();
            packetLossCell.className = packetLoss !== null && packetLoss >= diagnosticPacketLossPercent
                ? 'packet-loss-warning' : 'packet-loss-normal';
            packetLossCell.textContent = formatPacketLoss(agent.probe_successes, agent.probe_attempts);
            row.insertCell().textContent = formatMeasurementAge(agent.last_measurement_at);
            row.insertCell().textContent = formatMeasurementAge(agent.last_checked_at);
            row.insertCell().textContent = formatProbeSuccesses(agent.probe_successes, agent.probe_attempts);
            row.insertCell().textContent = agent.last_updated || '–';
        });
}

let callerUpdateInProgress = false;

function renderCallerDetails(element, fields) {
    element.replaceChildren();
    fields.forEach(([label, value, metric, available = true]) => {
        const term = document.createElement('dt');
        term.textContent = label;
        const description = document.createElement('dd');
        if (metric) {
            description.appendChild(metric === 'wifi'
                ? createWifiSignalDisplay(value, available)
                : createQualityDisplay(value, metric, available));
        } else {
            description.textContent = value || '–';
        }
        element.append(term, description);
    });
}

async function updateCallerView() {
    if (callerUpdateInProgress) {
        return;
    }
    callerUpdateInProgress = true;

    const ipElement = document.getElementById('callerIP');
    const message = document.getElementById('callerMessage');
    const deviceCard = document.getElementById('callerDeviceCard');
    const agentCard = document.getElementById('callerAgentCard');
    const meshMessage = document.getElementById('callerMeshMessage');
    const meshPath = document.getElementById('callerMeshPath');
    try {
        const response = await fetch('/api/caller');
        if (!response.ok) {
            throw new Error(`Aufrufer-API fehlgeschlagen: HTTP ${response.status}`);
        }
        const data = await response.json();
        ipElement.textContent = data.ip || 'Nicht ermittelbar';

        const device = data.device;
        const agent = data.agent;
        meshPath.replaceChildren();
        deviceCard.hidden = !device;
        agentCard.hidden = !agent;

        if (device) {
            renderCallerDetails(document.getElementById('callerDeviceDetails'), [
                ['Hostname', device.hostname],
                ['Status', device.status],
                ['MAC-Adresse', device.mac],
                ['Hersteller', device.manufacturer],
                ['Erkannter Dienst', device.port],
                ['Verbunden via', [device.mesh_icon, device.connected_via].filter(Boolean).join(' ')],
                ['Latenz', formatMilliseconds(device.latency_ms), 'latency', Number(device.latency_ms) > 0],
                ['Jitter', Number.isFinite(Number(device.jitter_ms)) ? `${Number(device.jitter_ms).toFixed(1)} ms` : 'Keine Messung', 'jitter', Number(device.latency_ms) > 0 && Number.isFinite(Number(device.jitter_ms))]
            ]);
        }

        if (agent) {
            const latencyMeasurement = formatMeasurementValue(agent.latency_ms, 'latency', agent.last_measurement_at, agent.probe_successes);
            const jitterMeasurement = formatMeasurementValue(agent.jitter_ms, 'jitter', agent.last_measurement_at, agent.probe_successes);
            renderCallerDetails(document.getElementById('callerAgentDetails'), [
                ['Hostname', agent.hostname],
                ['Repeater', agent.repeater_name],
                ['Zugangspunkt', agent.access_point],
                ['Internet-Latenz', latencyMeasurement.text, 'latency', latencyMeasurement.available],
                ['Jitter', jitterMeasurement.text, 'jitter', jitterMeasurement.available],
                ['WLAN-Signal', agent.wifi_rssi_dbm, 'wifi', Number(agent.wifi_rssi_dbm) < 0 && getMeasurementFreshness(agent.last_checked_at).fresh],
                ['Messalter', formatMeasurementAge(agent.last_measurement_at)],
                ['Letzte Prüfung', formatMeasurementAge(agent.last_checked_at)],
                ['Erfolgsquote', formatProbeSuccesses(agent.probe_successes, agent.probe_attempts)],
                ['Agent-Version', agent.version],
                ['Letztes Update', agent.last_updated]
            ]);
        }

        if (Array.isArray(data.mesh_path) && data.mesh_path.length > 0) {
            data.mesh_path.forEach(node => {
                const item = document.createElement('li');
                const card = document.createElement('div');
                card.className = 'caller-mesh-node';

                const kind = getMeshNodeKind(node);
                const typeIcon = kind === 'router' ? '🌐' :
                    kind === 'repeater' ? '📡' :
                        kind === 'powerline' ? '🔌' : '💻';
                card.classList.add(`caller-mesh-${kind}`);
                const name = document.createElement('strong');
                name.textContent = `${typeIcon} ${node.name || 'Unbekanntes Gerät'}`;
                card.appendChild(name);

                const details = [node.ip, node.mac, node.manufacturer].filter(Boolean);
                if (details.length > 0) {
                    const info = document.createElement('span');
                    info.textContent = details.join(' · ');
                    card.appendChild(info);
                }
                item.appendChild(card);
                meshPath.appendChild(item);
            });
            meshMessage.textContent = 'Verbindungspfad vom Router bis zum erkannten Aufrufer.';
            meshMessage.classList.remove('empty-state');
        } else {
            meshMessage.textContent = 'Für diesen Aufrufer wurde kein Pfad in der Mesh-Topologie gefunden.';
            meshMessage.classList.add('empty-state');
        }

        message.textContent = device || agent
            ? 'Der Aufrufer wurde in den erkannten Netzwerkdaten gefunden.'
            : 'Für diese IP-Adresse wurde noch kein Gerät und kein Agent erkannt.';
        message.classList.toggle('empty-state', !device && !agent);
    } catch (error) {
        message.textContent = 'Die Daten des Aufruferknotens konnten nicht geladen werden.';
        message.classList.add('empty-state');
        meshMessage.textContent = 'Der Mesh-Pfad konnte nicht geladen werden.';
        meshMessage.classList.add('empty-state');
        console.error('Fehler beim Abrufen der Aufruferdaten:', error);
    } finally {
        callerUpdateInProgress = false;
    }
}

function showSection(sectionId) {
    let section = document.getElementById(sectionId);
    if (!section || !section.classList.contains('page-section')) {
        section = document.getElementById('overview');
    }

    pageSections.forEach(page => {
        page.hidden = page !== section;
    });
    navigationLinks.forEach(link => {
        if (link.hash === '#' + sectionId) {
            link.setAttribute('aria-current', 'page');
        } else {
            link.removeAttribute('aria-current');
        }
    });

    if (sectionId === 'overview') {
        deviceChart.resize();
        latencyChart.resize();
    } else if (sectionId === 'internet') {
        diagnosticChart.resize();
    }
}

navigationLinks.forEach(link => {
    link.addEventListener('click', event => {
        event.preventDefault();
        const sectionId = link.hash.slice(1);
        if (window.location.hash !== link.hash) {
            window.history.pushState(null, '', link.hash);
        }
        showSection(sectionId);
        if (sectionId === 'caller') {
            updateCallerView();
        }
    });
});

window.addEventListener('popstate', () => {
    const sectionId = window.location.hash.slice(1) || 'overview';
    showSection(sectionId);
    if (sectionId === 'caller') {
        updateCallerView();
    }
});

const ctxDevice = document.getElementById('deviceChart').getContext('2d');
const ctxLatency = document.getElementById('latencyChart').getContext('2d');

Chart.defaults.color = '#e0e0e0';
Chart.defaults.borderColor = '#333';

const deviceChart = new Chart(ctxDevice, {
    type: 'line',
    data: {
        labels: [],
        datasets: [
            { label: 'Geräte Online', data: [], borderColor: '#4caf50', backgroundColor: 'rgba(76, 175, 80, 0.1)', fill: true, tension: 0.3, yAxisID: 'y' },
            { label: 'Internet-Latenz (ms)', data: [], borderColor: '#ff9800', backgroundColor: 'rgba(255, 152, 0, 0.0)', borderDash: [5,5], fill: false, tension: 0.3, yAxisID: 'y1' }
        ]
    },
    options: {
        responsive: true,
        animation: { duration: 0 },
        scales: {
            y: { type: 'linear', display: true, position: 'left', beginAtZero: true, title: {display: true, text: 'Geräte'} },
            y1: { type: 'linear', display: true, position: 'right', beginAtZero: true, grid: {drawOnChartArea: false}, title: {display: true, text: 'ms'} }
        }
    }
});

const latencyChart = new Chart(ctxLatency, {
    type: 'line',
    data: {
        labels: [],
        datasets: [
            { label: 'Ø Lokale Latenz (ms)', data: [], borderColor: '#2196f3', backgroundColor: 'rgba(33, 150, 243, 0.1)', fill: true, tension: 0.3 },
            { label: 'Ø Internet-Latenz (WAN)', data: [], borderColor: '#e91e63', backgroundColor: 'rgba(233, 30, 99, 0.1)', fill: true, tension: 0.3 }
        ]
    },
    options: { responsive: true, animation: { duration: 0 }, scales: { y: { beginAtZero: true } } }
});

const diagnosticChart = new Chart(document.getElementById('diagnosticChart').getContext('2d'), {
    type: 'line',
    data: {
        labels: [],
        datasets: [
            {
                label: 'Latenz (ms)',
                data: [],
                borderColor: '#42a5f5',
                backgroundColor: 'rgba(66, 165, 245, 0.1)',
                yAxisID: 'latency',
                spanGaps: false,
                tension: 0.25
            },
            {
                label: 'Jitter (ms)',
                data: [],
                borderColor: '#ffb74d',
                backgroundColor: 'rgba(255, 183, 77, 0.1)',
                yAxisID: 'jitter',
                spanGaps: false,
                tension: 0.25
            },
            {
                label: 'WLAN-Signal (dBm)',
                data: [],
                borderColor: '#81c784',
                backgroundColor: 'rgba(129, 199, 132, 0.1)',
                yAxisID: 'wifi',
                spanGaps: false,
                tension: 0.25
            }
        ]
    },
    options: {
        responsive: true,
        maintainAspectRatio: false,
        animation: { duration: 0 },
        interaction: { intersect: false, mode: 'index' },
        scales: {
            latency: {
                type: 'linear',
                position: 'left',
                beginAtZero: true,
                title: { display: true, text: 'Latenz (ms)' }
            },
            jitter: {
                type: 'linear',
                position: 'right',
                beginAtZero: true,
                grid: { drawOnChartArea: false },
                title: { display: true, text: 'Jitter (ms)' }
            },
            wifi: {
                type: 'linear',
                position: 'right',
                min: -100,
                max: -30,
                grid: { drawOnChartArea: false },
                title: { display: true, text: 'WLAN (dBm)' }
            }
        }
    }
});

document.getElementById('diagnosticAgentSelect').addEventListener('change', updateDiagnosticChart);

showSection(window.location.hash.slice(1) || 'overview');
if (window.location.hash === '#caller') {
    updateCallerView();
}

function formatDeviceType(deviceType) {
    const types = {
        fritzbox: 'FRITZ!Box',
        router: 'Router',
        repeater: 'Repeater',
        sauger: 'Sauger',
        smarthome_hub: 'Smart Home Hub',
        powerline: 'Powerline',
        client: 'Unbekanntes Gerät'
    };
    const normalizedType = typeof deviceType === 'string' ? deviceType.toLowerCase() : '';
    return types[normalizedType] || 'Unbekanntes Gerät';
}

function pluginTypeLabel(type) {
    const labels = {
        mesh: 'Mesh-Hierarchie',
        webfiles: 'Webfiles-Datastore'
    };
    return labels[type] || 'Sonstiges Plugin';
}

const apiDocumentationGroups = [
    {
        title: 'Netzwerkanalyse',
        endpoints: [
            { method: 'GET', path: '/api/data', description: 'Alle Geräte-, Agent-, Verlauf-, WAN- und Mesh-Daten.' },
            { method: 'GET', path: '/api/caller', description: 'Gerät, Agent und Mesh-Pfad des Aufrufers.' },
            { method: 'GET', path: '/api/recommendations', description: 'Automatisch erzeugte Netzwerkempfehlungen.' }
        ]
    },
    {
        title: 'Mesh und Plugins',
        endpoints: [
            { method: 'GET', path: '/api/mesh', description: 'Aktuelle Mesh-Hierarchie.' },
            { method: 'GET', path: '/api/plugins', description: 'Alle registrierten Plugins und deren Status.' },
            { method: 'GET', path: '/api/plugins/{id}', description: 'Status eines einzelnen Plugins.' },
            { method: 'POST', path: '/api/plugins/{id}', description: 'Plugin mit {"enabled": true|false} aktivieren oder deaktivieren.' }
        ]
    },
    {
        title: 'Server und Updates',
        endpoints: [
            { method: 'GET', path: '/api/is-main-server', description: 'Server-Identifikation für die Agentenerkennung.' },
            { method: 'GET', path: '/api/server-version', description: 'Aktuelle Analyzer-Version.' },
            { method: 'GET', path: '/api/agent-version', description: 'Aktuelle Agent-Version.' },
            { method: 'GET', path: '/api/agent-binary', description: 'Agenten-Binärdatei zum Download.' }
        ]
    },
    {
        title: 'Webfiles',
        endpoints: [
            { method: 'GET', path: '/datastore', description: 'Alle Webfiles als JSON oder XML abrufen.' },
            { method: 'POST', path: '/datastore', description: 'Webfiles-Operation wie retrieve, search, latest oder next ausführen.' },
            { method: 'GET', path: '/api/webfiles', description: 'Alias für das Webfiles-Datastore.' },
            { method: 'POST', path: '/api/webfiles', description: 'Alias für Webfiles-Datastore-Operationen.' }
        ]
    },
    {
        title: 'Agent',
        endpoints: [
            { method: 'GET', path: 'http://localhost:8081/data', description: 'Lokale Messdaten eines Network Analyzer Agenten.' }
        ]
    }
];

function renderApiDocumentation(filterText = '') {
    const container = document.getElementById('apiDocsGroups');
    if (!container) return;

    const filter = filterText.trim().toLowerCase();
    container.replaceChildren();

    apiDocumentationGroups.forEach(group => {
        const endpoints = group.endpoints.filter(endpoint => {
            if (!filter) return true;
            return `${group.title} ${endpoint.method} ${endpoint.path} ${endpoint.description}`.toLowerCase().includes(filter);
        });
        if (endpoints.length === 0) return;

        const groupElement = document.createElement('section');
        groupElement.className = 'api-docs-group';
        const heading = document.createElement('h3');
        heading.textContent = group.title;
        groupElement.appendChild(heading);

        const table = document.createElement('div');
        table.className = 'api-docs-list';
        endpoints.forEach(endpoint => {
            const row = document.createElement('article');
            row.className = 'api-docs-endpoint';
            const method = document.createElement('span');
            method.className = `api-method api-method-${endpoint.method.toLowerCase()}`;
            method.textContent = endpoint.method;
            let path;
            if (endpoint.method === 'GET' && !endpoint.path.includes('{')) {
                path = document.createElement('a');
                path.href = endpoint.path.startsWith('http') ? endpoint.path : endpoint.path;
                path.target = endpoint.path.startsWith('http') ? '_blank' : '_blank';
                path.rel = 'noopener noreferrer';
            } else {
                path = document.createElement('code');
            }
            path.textContent = endpoint.path;
            const description = document.createElement('p');
            description.textContent = endpoint.description;
            row.append(method, path, description);
            table.appendChild(row);
        });

        groupElement.appendChild(table);
        container.appendChild(groupElement);
    });

    if (container.childElementCount === 0) {
        const empty = document.createElement('p');
        empty.className = 'empty-state';
        empty.textContent = 'Keine API passend zur Suche.';
        container.appendChild(empty);
    }
}

const apiDocsFilter = document.getElementById('apiDocsFilter');
if (apiDocsFilter) {
    apiDocsFilter.addEventListener('input', event => renderApiDocumentation(event.target.value));
}
renderApiDocumentation();

async function loadPluginStates() {
    const container = document.getElementById('pluginList');
    if (!container) return;

    try {
        const response = await fetch('/api/plugins');
        if (!response.ok) {
            throw new Error(`HTTP ${response.status}`);
        }
        const data = await response.json();
        const pluginStates = Array.isArray(data.plugins) ? data.plugins : [];
        container.replaceChildren();

        if (pluginStates.length === 0) {
            const empty = document.createElement('p');
            empty.className = 'empty-state';
            empty.textContent = 'Keine Plugins registriert.';
            container.appendChild(empty);
            return;
        }

        pluginStates.forEach(plugin => {
            const card = document.createElement('article');
            card.className = `card plugin-card ${plugin.enabled ? 'plugin-enabled' : 'plugin-disabled'}`;

            const title = document.createElement('h3');
            title.textContent = plugin.name || plugin.id;

            const type = document.createElement('span');
            type.className = 'plugin-type';
            type.textContent = pluginTypeLabel(plugin.type);

            const description = document.createElement('p');
            description.textContent = plugin.description || '';

            const status = document.createElement('span');
            status.className = `plugin-status ${plugin.enabled ? 'plugin-status-active' : 'plugin-status-inactive'}`;
            status.textContent = plugin.enabled ? 'Aktiviert' : 'Deaktiviert';

            const toggle = document.createElement('label');
            toggle.className = 'plugin-toggle';
            const checkbox = document.createElement('input');
            checkbox.type = 'checkbox';
            checkbox.checked = Boolean(plugin.enabled);
            checkbox.setAttribute('aria-label', `${plugin.name || plugin.id} ${plugin.enabled ? 'deaktivieren' : 'aktivieren'}`);

            checkbox.addEventListener('change', async () => {
                checkbox.disabled = true;
                status.textContent = 'Wird gespeichert...';
                try {
                    const updateResponse = await fetch(`/api/plugins/${encodeURIComponent(plugin.id)}`, {
                        method: 'POST',
                        headers: { 'Content-Type': 'application/json' },
                        body: JSON.stringify({ enabled: checkbox.checked })
                    });
                    if (!updateResponse.ok) {
                        throw new Error(`HTTP ${updateResponse.status}`);
                    }
                    await loadPluginStates();
                } catch (error) {
                    console.error('Plugin-Status konnte nicht geändert werden:', error);
                    checkbox.checked = !checkbox.checked;
                    status.textContent = plugin.enabled ? 'Aktiviert' : 'Deaktiviert';
                    checkbox.disabled = false;
                }
            });

            const toggleText = document.createElement('span');
            toggleText.textContent = plugin.enabled ? 'Deaktivieren' : 'Aktivieren';
            toggle.append(checkbox, toggleText);

            card.append(title, type, description, status, toggle);
            container.appendChild(card);
        });
    } catch (error) {
        console.error('Plugin-Status konnte nicht geladen werden:', error);
        container.innerHTML = '<p class="load-error" role="alert">Plugin-Status konnte nicht geladen werden.</p>';
    }
}

async function updateDashboard() {
    try {
        const res = await fetch('/api/data');
        if (!res.ok) {
            throw new Error(`API-Anfrage fehlgeschlagen: HTTP ${res.status}`);
        }
        const data = await res.json();
        updateMeshView(data.mesh_tree, data.last_mesh_update);
        const devices = Array.isArray(data.devices) ? data.devices : [];
        const agents = data.agents && typeof data.agents === 'object' ? data.agents : {};
        document.getElementById('deviceCount').textContent = devices.length;
        document.getElementById('agentCount').textContent = Object.keys(agents).length;
        recordAgentDiagnosticSamples(agents);
        updateNetworkStructureTips(data.recommendations);
        updateNetworkAlerts(agents);
        updateDiagnosticChart();
        updateInternetView(data, agents);

        const labels = data.history.map(h => h.time);
        const activeData = data.history.map(h => h.active);
        const wanLatencyData = data.history.map(h =>
            h.wan_probe_successes > 0 ? h.wan_latency_ms : null
        );
        const localLatencyData = data.history.map(h => h.avg_latency);

        deviceChart.data.labels = labels;
        deviceChart.data.datasets[0].data = activeData;
        deviceChart.data.datasets[1].data = wanLatencyData;
        deviceChart.update();

        latencyChart.data.labels = labels;
        latencyChart.data.datasets[0].data = localLatencyData;
        latencyChart.data.datasets[1].data = wanLatencyData;
        latencyChart.update();

        const agentBody = document.getElementById('agentTable');
        if (Object.keys(agents).length > 0) {
            agentBody.replaceChildren();
            Object.values(agents).forEach(a => {
                const row = agentBody.insertRow();
                [
                    a.last_updated || '–',
                    a.ip || '–',
                    a.hostname || '–',
                    a.version ? `v${a.version}` : 'v1.0',
                    a.repeater_name || '🔌 LAN'
                ].forEach(value => row.insertCell().textContent = value);

                const latencyMeasurement = formatMeasurementValue(a.latency_ms, 'latency', a.last_measurement_at, a.probe_successes);
                row.insertCell().appendChild(createQualityDisplay(
                    latencyMeasurement.text,
                    'latency',
                    latencyMeasurement.available
                ));
                const jitterMeasurement = formatMeasurementValue(a.jitter_ms, 'jitter', a.last_measurement_at, a.probe_successes);
                row.insertCell().appendChild(createQualityDisplay(
                    jitterMeasurement.text,
                    'jitter',
                    jitterMeasurement.available
                ));
                const wifiFreshness = getMeasurementFreshness(a.last_checked_at);
                const wifiAvailable = Number(a.wifi_rssi_dbm) < 0 && wifiFreshness.fresh;
                row.insertCell().appendChild(createWifiSignalDisplay(
                    a.wifi_rssi_dbm,
                    wifiAvailable,
                    '🔌 LAN'
                ));
                const packetLoss = getPacketLossPercent(a.probe_successes, a.probe_attempts);
                const packetLossCell = row.insertCell();
                packetLossCell.className = packetLoss !== null && packetLoss >= diagnosticPacketLossPercent
                    ? 'packet-loss-warning' : 'packet-loss-normal';
                packetLossCell.textContent = formatPacketLoss(a.probe_successes, a.probe_attempts);
                row.insertCell().textContent = formatMeasurementAge(a.last_measurement_at);
                row.insertCell().textContent = formatMeasurementAge(a.last_checked_at);
                row.insertCell().textContent = formatProbeSuccesses(a.probe_successes, a.probe_attempts);
                appendAgentMeshPath(agentBody, a, data.mesh_tree);
            });
        } else {
            agentBody.innerHTML = '<tr><td colspan="12" style="color: #888; font-style: italic;">Warte auf Agenten (Port 8081)...</td></tr>';
        }

        const tbody = document.getElementById('deviceTable');
        tbody.replaceChildren();

        devices.forEach(d => {
            const statusClass = d.status.startsWith('Fehlt') ? 'status-Fehlt' : 'status-Online';
            const hasMeasurement = !d.status.startsWith('Fehlt') && Number(d.latency_ms) >= 0;

            const connectedVia = d.connected_via || d.connectedVia || 'Unbekannt';
            const meshIcon = d.mesh_icon || '❓';
            const portValue = d.port || 'Unbekannt';

            const row = tbody.insertRow();
            const statusCell = row.insertCell();
            statusCell.className = statusClass;
            statusCell.textContent = d.status;

            const ipCell = row.insertCell();
            if ((portValue.includes('Web') || portValue.includes('UPnP')) && !d.status.startsWith('Fehlt')) {
                const scheme = portValue.includes('HTTPS') ? 'https://' : 'http://';
                let linkUrl = `${scheme}${d.ip}`;
                if (portValue.includes('Alt')) {
                    linkUrl = `${scheme}${d.ip}:8080`;
                }
                const link = document.createElement('a');
                link.href = linkUrl;
                link.target = '_blank';
                link.rel = 'noopener noreferrer';
                link.className = 'device-web-link';
                link.title = 'Webinterface öffnen';
                link.textContent = `🔗 ${d.ip}`;
                ipCell.appendChild(link);
            } else {
                ipCell.textContent = d.ip || '–';
            }

            const macCell = row.insertCell();
            macCell.className = 'mac-text';
            macCell.textContent = d.mac || '–';
            row.insertCell().textContent = d.manufacturer || 'Unbekannt';
            row.insertCell().textContent = d.hostname || '–';
            row.insertCell().textContent = formatDeviceType(d.device_type);

            const meshCell = row.insertCell();
            meshCell.className = connectedVia === 'Unbekannt' ? 'mesh-unknown' : 'mesh-connected';
            meshCell.textContent = connectedVia === 'Unbekannt' ? '❓ Unbekannt' : `${meshIcon} ${connectedVia}`;
            row.insertCell().textContent = portValue;
            row.insertCell().appendChild(createQualityDisplay(
                hasMeasurement ? `${Number(d.latency_ms).toFixed(1)} ms` : 'Keine Messung',
                'latency',
                hasMeasurement
            ));
            const jitterAvailable = hasMeasurement && Number.isFinite(Number(d.jitter_ms));
            row.insertCell().appendChild(createQualityDisplay(
                jitterAvailable ? `${Number(d.jitter_ms).toFixed(1)} ms` : 'Keine Messung',
                'jitter',
                jitterAvailable
            ));
        });
        updateDeviceAccessPointTable(devices);

        if (!document.getElementById('caller').hidden) {
            updateCallerView();
        }
    } catch (err) {
        console.error("Fehler beim Abrufen der Daten:", err);
    }
}

setInterval(updateDashboard, 5000);
setInterval(loadPluginStates, 5000);
loadPluginStates();
updateDashboard();
