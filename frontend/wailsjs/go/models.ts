export namespace actions {
	
	export class LogEntry {
	    // Go type: time
	    timestamp: any;
	    kind: string;
	    event: string;
	    target: string;
	    ok: boolean;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new LogEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.timestamp = this.convertValues(source["timestamp"], null);
	        this.kind = source["kind"];
	        this.event = source["event"];
	        this.target = source["target"];
	        this.ok = source["ok"];
	        this.message = source["message"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace conflict {
	
	export class ObservedMAC {
	    mac: string;
	    vendor: string;
	    count: number;
	    // Go type: time
	    firstSeen: any;
	    // Go type: time
	    lastSeen: any;
	
	    static createFrom(source: any = {}) {
	        return new ObservedMAC(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mac = source["mac"];
	        this.vendor = source["vendor"];
	        this.count = source["count"];
	        this.firstSeen = this.convertValues(source["firstSeen"], null);
	        this.lastSeen = this.convertValues(source["lastSeen"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Report {
	    ip: string;
	    samples: number;
	    conflictDetected: boolean;
	    confidence: string;
	    macs: ObservedMAC[];
	    ttls: number[];
	    reasons: string[];
	    recommendation: string;
	    isSelfIp: boolean;
	    selfAdapter?: string;
	    gatewayUrl?: string;
	    // Go type: time
	    checkedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ip = source["ip"];
	        this.samples = source["samples"];
	        this.conflictDetected = source["conflictDetected"];
	        this.confidence = source["confidence"];
	        this.macs = this.convertValues(source["macs"], ObservedMAC);
	        this.ttls = source["ttls"];
	        this.reasons = source["reasons"];
	        this.recommendation = source["recommendation"];
	        this.isSelfIp = source["isSelfIp"];
	        this.selfAdapter = source["selfAdapter"];
	        this.gatewayUrl = source["gatewayUrl"];
	        this.checkedAt = this.convertValues(source["checkedAt"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace diag {
	
	export class Config {
	    target: string;
	    count: number;
	    intervalMs: number;
	    timeoutMs: number;
	    checkArp: boolean;
	    tcpPort: number;
	    stopOnReply: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.target = source["target"];
	        this.count = source["count"];
	        this.intervalMs = source["intervalMs"];
	        this.timeoutMs = source["timeoutMs"];
	        this.checkArp = source["checkArp"];
	        this.tcpPort = source["tcpPort"];
	        this.stopOnReply = source["stopOnReply"];
	    }
	}

}

export namespace diff {
	
	export class Item {
	    status: string;
	    key: string;
	    ip: string;
	    oldIp?: string;
	    mac: string;
	    oldMac?: string;
	    name: string;
	    vendor: string;
	    deviceType: string;
	    portsAdded?: number[];
	    portsRemoved?: number[];
	    details: string;
	
	    static createFrom(source: any = {}) {
	        return new Item(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.status = source["status"];
	        this.key = source["key"];
	        this.ip = source["ip"];
	        this.oldIp = source["oldIp"];
	        this.mac = source["mac"];
	        this.oldMac = source["oldMac"];
	        this.name = source["name"];
	        this.vendor = source["vendor"];
	        this.deviceType = source["deviceType"];
	        this.portsAdded = source["portsAdded"];
	        this.portsRemoved = source["portsRemoved"];
	        this.details = source["details"];
	    }
	}
	export class Report {
	    baseLabel: string;
	    targetLabel: string;
	    // Go type: time
	    generatedAt: any;
	    baseCount: number;
	    targetCount: number;
	    addedCount: number;
	    removedCount: number;
	    changedCount: number;
	    unchangedCount: number;
	    items: Item[];
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.baseLabel = source["baseLabel"];
	        this.targetLabel = source["targetLabel"];
	        this.generatedAt = this.convertValues(source["generatedAt"], null);
	        this.baseCount = source["baseCount"];
	        this.targetCount = source["targetCount"];
	        this.addedCount = source["addedCount"];
	        this.removedCount = source["removedCount"];
	        this.changedCount = source["changedCount"];
	        this.unchangedCount = source["unchangedCount"];
	        this.items = this.convertValues(source["items"], Item);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace fingerprint {
	
	export class OnlineVendorMatch {
	    source: string;
	    vendor?: string;
	    found: boolean;
	    isPrivate?: boolean;
	    blockType?: string;
	    country?: string;
	    updated?: string;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new OnlineVendorMatch(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.source = source["source"];
	        this.vendor = source["vendor"];
	        this.found = source["found"];
	        this.isPrivate = source["isPrivate"];
	        this.blockType = source["blockType"];
	        this.country = source["country"];
	        this.updated = source["updated"];
	        this.error = source["error"];
	    }
	}
	export class VendorCrossCheck {
	    mac: string;
	    randomized: boolean;
	    localVendor: string;
	    matches: OnlineVendorMatch[];
	    different: boolean;
	    bestOnline?: string;
	    // Go type: time
	    checkedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new VendorCrossCheck(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mac = source["mac"];
	        this.randomized = source["randomized"];
	        this.localVendor = source["localVendor"];
	        this.matches = this.convertValues(source["matches"], OnlineVendorMatch);
	        this.different = source["different"];
	        this.bestOnline = source["bestOnline"];
	        this.checkedAt = this.convertValues(source["checkedAt"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace models {
	
	export class BackgroundConfig {
	    passiveEnabled: boolean;
	    heartbeatEnabled: boolean;
	    heartbeatSec: number;
	    netChangeEnabled: boolean;
	
	    static createFrom(source: any = {}) {
	        return new BackgroundConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.passiveEnabled = source["passiveEnabled"];
	        this.heartbeatEnabled = source["heartbeatEnabled"];
	        this.heartbeatSec = source["heartbeatSec"];
	        this.netChangeEnabled = source["netChangeEnabled"];
	    }
	}
	export class HostActionRule {
	    key: string;
	    label?: string;
	    mode: string;
	    events?: string[];
	    overrideChannels?: boolean;
	    popupEnabled?: boolean;
	    soundEnabled?: boolean;
	    webhookEnabled?: boolean;
	    scriptEnabled?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new HostActionRule(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.label = source["label"];
	        this.mode = source["mode"];
	        this.events = source["events"];
	        this.overrideChannels = source["overrideChannels"];
	        this.popupEnabled = source["popupEnabled"];
	        this.soundEnabled = source["soundEnabled"];
	        this.webhookEnabled = source["webhookEnabled"];
	        this.scriptEnabled = source["scriptEnabled"];
	    }
	}
	export class ActionConfig {
	    soundEnabled: boolean;
	    actionsMuted?: boolean;
	    popupEnabled: boolean;
	    popupCorner: string;
	    popupDurationSec: number;
	    webhookEnabled: boolean;
	    webhookUrl: string;
	    webhookFormat: string;
	    webhookToken: string;
	    scriptEnabled: boolean;
	    scriptCommand: string;
	    events: string[];
	    ignoreRandomizedMac: boolean;
	    ignoreTypes: string[];
	    ignoreHosts: string[];
	    hostRules?: HostActionRule[];
	    background: BackgroundConfig;
	
	    static createFrom(source: any = {}) {
	        return new ActionConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.soundEnabled = source["soundEnabled"];
	        this.actionsMuted = source["actionsMuted"];
	        this.popupEnabled = source["popupEnabled"];
	        this.popupCorner = source["popupCorner"];
	        this.popupDurationSec = source["popupDurationSec"];
	        this.webhookEnabled = source["webhookEnabled"];
	        this.webhookUrl = source["webhookUrl"];
	        this.webhookFormat = source["webhookFormat"];
	        this.webhookToken = source["webhookToken"];
	        this.scriptEnabled = source["scriptEnabled"];
	        this.scriptCommand = source["scriptCommand"];
	        this.events = source["events"];
	        this.ignoreRandomizedMac = source["ignoreRandomizedMac"];
	        this.ignoreTypes = source["ignoreTypes"];
	        this.ignoreHosts = source["ignoreHosts"];
	        this.hostRules = this.convertValues(source["hostRules"], HostActionRule);
	        this.background = this.convertValues(source["background"], BackgroundConfig);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class AdapterInfo {
	    id: string;
	    name: string;
	    description: string;
	    type: string;
	    ip: string;
	    mask: string;
	    cidr: string;
	    firstIp?: string;
	    lastIp?: string;
	    gateway: string;
	    mac: string;
	    ifIndex?: number;
	    siblingCount?: number;
	    allSubnets?: string;
	    isUp: boolean;
	    isWireless: boolean;
	    hostCount: number;
	
	    static createFrom(source: any = {}) {
	        return new AdapterInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.type = source["type"];
	        this.ip = source["ip"];
	        this.mask = source["mask"];
	        this.cidr = source["cidr"];
	        this.firstIp = source["firstIp"];
	        this.lastIp = source["lastIp"];
	        this.gateway = source["gateway"];
	        this.mac = source["mac"];
	        this.ifIndex = source["ifIndex"];
	        this.siblingCount = source["siblingCount"];
	        this.allSubnets = source["allSubnets"];
	        this.isUp = source["isUp"];
	        this.isWireless = source["isWireless"];
	        this.hostCount = source["hostCount"];
	    }
	}
	export class MonitorConfig {
	    enabled: boolean;
	    intervalSec: number;
	    graceCycles: number;
	    trackPorts: boolean;
	    trackIpMac: boolean;
	    trackMissing: boolean;
	    emitDupMac: boolean;
	    notifySound: boolean;
	    keepOfflineRows: boolean;
	    showParkedRows?: boolean;
	    notifyParkedReturn?: boolean;
	    trackIpHistory?: boolean;
	    ipHistoryMax?: number;
	    minReliableRuns: number;
	    actions: ActionConfig;
	
	    static createFrom(source: any = {}) {
	        return new MonitorConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.intervalSec = source["intervalSec"];
	        this.graceCycles = source["graceCycles"];
	        this.trackPorts = source["trackPorts"];
	        this.trackIpMac = source["trackIpMac"];
	        this.trackMissing = source["trackMissing"];
	        this.emitDupMac = source["emitDupMac"];
	        this.notifySound = source["notifySound"];
	        this.keepOfflineRows = source["keepOfflineRows"];
	        this.showParkedRows = source["showParkedRows"];
	        this.notifyParkedReturn = source["notifyParkedReturn"];
	        this.trackIpHistory = source["trackIpHistory"];
	        this.ipHistoryMax = source["ipHistoryMax"];
	        this.minReliableRuns = source["minReliableRuns"];
	        this.actions = this.convertValues(source["actions"], ActionConfig);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class WindowBounds {
	    x: number;
	    y: number;
	    width: number;
	    height: number;
	    maximized?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new WindowBounds(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.x = source["x"];
	        this.y = source["y"];
	        this.width = source["width"];
	        this.height = source["height"];
	        this.maximized = source["maximized"];
	    }
	}
	export class AppSettings {
	    theme: string;
	    density: string;
	    defaultProfile: string;
	    activeProfileId: string;
	    persistResults: boolean;
	    persistEvents: boolean;
	    persistAnnotations: boolean;
	    persistOptions: boolean;
	    groupByColor: boolean;
	    groupBySubnet?: boolean;
	    hideMobileAndHopping?: boolean;
	    lastTargets: string;
	    lastExclude: string;
	    ouiUpdatedAt: string;
	    ouiCount: number;
	    portableMode: boolean;
	    minimizeToTray: boolean;
	    closeAction: string;
	    scanOnStartup: boolean;
	    watchOnStartup?: boolean;
	    scanOnStartupKnownOnly: boolean;
	    columnOrder?: string[];
	    hiddenColumns?: string[];
	    columnWidths?: Record<string, number>;
	    hiddenCtxItems?: string[];
	    inspectorDisabled?: boolean;
	    lastAdapterId?: string;
	    adapterTargets?: Record<string, string>;
	    mainWindow?: WindowBounds;
	    diagWindow?: WindowBounds;
	    monitor: MonitorConfig;
	
	    static createFrom(source: any = {}) {
	        return new AppSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.theme = source["theme"];
	        this.density = source["density"];
	        this.defaultProfile = source["defaultProfile"];
	        this.activeProfileId = source["activeProfileId"];
	        this.persistResults = source["persistResults"];
	        this.persistEvents = source["persistEvents"];
	        this.persistAnnotations = source["persistAnnotations"];
	        this.persistOptions = source["persistOptions"];
	        this.groupByColor = source["groupByColor"];
	        this.groupBySubnet = source["groupBySubnet"];
	        this.hideMobileAndHopping = source["hideMobileAndHopping"];
	        this.lastTargets = source["lastTargets"];
	        this.lastExclude = source["lastExclude"];
	        this.ouiUpdatedAt = source["ouiUpdatedAt"];
	        this.ouiCount = source["ouiCount"];
	        this.portableMode = source["portableMode"];
	        this.minimizeToTray = source["minimizeToTray"];
	        this.closeAction = source["closeAction"];
	        this.scanOnStartup = source["scanOnStartup"];
	        this.watchOnStartup = source["watchOnStartup"];
	        this.scanOnStartupKnownOnly = source["scanOnStartupKnownOnly"];
	        this.columnOrder = source["columnOrder"];
	        this.hiddenColumns = source["hiddenColumns"];
	        this.columnWidths = source["columnWidths"];
	        this.hiddenCtxItems = source["hiddenCtxItems"];
	        this.inspectorDisabled = source["inspectorDisabled"];
	        this.lastAdapterId = source["lastAdapterId"];
	        this.adapterTargets = source["adapterTargets"];
	        this.mainWindow = this.convertValues(source["mainWindow"], WindowBounds);
	        this.diagWindow = this.convertValues(source["diagWindow"], WindowBounds);
	        this.monitor = this.convertValues(source["monitor"], MonitorConfig);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class ChangeEvent {
	    id: number;
	    // Go type: time
	    timestamp: any;
	    cycle: number;
	    type: string;
	    severity: string;
	    key: string;
	    ip: string;
	    mac: string;
	    name: string;
	    vendor: string;
	    deviceType?: string;
	    group?: string;
	    randomizedMac?: boolean;
	    details: string;
	    oldValue?: string;
	    newValue?: string;
	    acknowledged?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ChangeEvent(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.timestamp = this.convertValues(source["timestamp"], null);
	        this.cycle = source["cycle"];
	        this.type = source["type"];
	        this.severity = source["severity"];
	        this.key = source["key"];
	        this.ip = source["ip"];
	        this.mac = source["mac"];
	        this.name = source["name"];
	        this.vendor = source["vendor"];
	        this.deviceType = source["deviceType"];
	        this.group = source["group"];
	        this.randomizedMac = source["randomizedMac"];
	        this.details = source["details"];
	        this.oldValue = source["oldValue"];
	        this.newValue = source["newValue"];
	        this.acknowledged = source["acknowledged"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ServiceInfo {
	    port: number;
	    proto: string;
	    name: string;
	    banner?: string;
	    product?: string;
	
	    static createFrom(source: any = {}) {
	        return new ServiceInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.port = source["port"];
	        this.proto = source["proto"];
	        this.name = source["name"];
	        this.banner = source["banner"];
	        this.product = source["product"];
	    }
	}
	export class Host {
	    ip: string;
	    subnet?: string;
	    mac: string;
	    hostname: string;
	    netbiosName?: string;
	    workgroup?: string;
	    mdnsHostname?: string;
	    mdnsServices?: string[];
	    upnpName?: string;
	    upnpManufacturer?: string;
	    upnpModel?: string;
	    upnpServer?: string;
	    httpTitle?: string;
	    httpServer?: string;
	    tlsSubject?: string;
	    tlsIssuer?: string;
	    sshBanner?: string;
	    rtspServer?: string;
	    vendor: string;
	    randomizedMac: boolean;
	    duplicateMac?: boolean;
	    deviceType: string;
	    typeReason?: string;
	    typeConfidence?: number;
	    osHint?: string;
	    ttl?: number;
	    online: boolean;
	    probing?: boolean;
	    monitorState?: string;
	    missedCount?: number;
	    lastChange?: string;
	    watchSeen?: number;
	    watchTotal?: number;
	    reliabilityPct?: number;
	    reliabilityLabel?: string;
	    isSelf: boolean;
	    isGateway: boolean;
	    rttMs: number;
	    openPorts: number[];
	    services?: ServiceInfo[];
	    discoveryModes: string[];
	    // Go type: time
	    firstSeen: any;
	    // Go type: time
	    lastSeen: any;
	    alias?: string;
	    notes?: string;
	    group?: string;
	    color?: string;
	    typeOverride?: string;
	    vendorOverride?: string;
	    observedName?: string;
	    nameSource?: string;
	    uplinkParent?: string;
	    uplinkPort?: string;
	    parked?: boolean;
	    parkedNote?: string;
	    notifyOnReturn?: boolean;
	    hopping?: boolean;
	    inBaseline?: boolean;
	    ignoreReliability?: boolean;
	    sharedIp?: boolean;
	    ipHistoryCount?: number;
	
	    static createFrom(source: any = {}) {
	        return new Host(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ip = source["ip"];
	        this.subnet = source["subnet"];
	        this.mac = source["mac"];
	        this.hostname = source["hostname"];
	        this.netbiosName = source["netbiosName"];
	        this.workgroup = source["workgroup"];
	        this.mdnsHostname = source["mdnsHostname"];
	        this.mdnsServices = source["mdnsServices"];
	        this.upnpName = source["upnpName"];
	        this.upnpManufacturer = source["upnpManufacturer"];
	        this.upnpModel = source["upnpModel"];
	        this.upnpServer = source["upnpServer"];
	        this.httpTitle = source["httpTitle"];
	        this.httpServer = source["httpServer"];
	        this.tlsSubject = source["tlsSubject"];
	        this.tlsIssuer = source["tlsIssuer"];
	        this.sshBanner = source["sshBanner"];
	        this.rtspServer = source["rtspServer"];
	        this.vendor = source["vendor"];
	        this.randomizedMac = source["randomizedMac"];
	        this.duplicateMac = source["duplicateMac"];
	        this.deviceType = source["deviceType"];
	        this.typeReason = source["typeReason"];
	        this.typeConfidence = source["typeConfidence"];
	        this.osHint = source["osHint"];
	        this.ttl = source["ttl"];
	        this.online = source["online"];
	        this.probing = source["probing"];
	        this.monitorState = source["monitorState"];
	        this.missedCount = source["missedCount"];
	        this.lastChange = source["lastChange"];
	        this.watchSeen = source["watchSeen"];
	        this.watchTotal = source["watchTotal"];
	        this.reliabilityPct = source["reliabilityPct"];
	        this.reliabilityLabel = source["reliabilityLabel"];
	        this.isSelf = source["isSelf"];
	        this.isGateway = source["isGateway"];
	        this.rttMs = source["rttMs"];
	        this.openPorts = source["openPorts"];
	        this.services = this.convertValues(source["services"], ServiceInfo);
	        this.discoveryModes = source["discoveryModes"];
	        this.firstSeen = this.convertValues(source["firstSeen"], null);
	        this.lastSeen = this.convertValues(source["lastSeen"], null);
	        this.alias = source["alias"];
	        this.notes = source["notes"];
	        this.group = source["group"];
	        this.color = source["color"];
	        this.typeOverride = source["typeOverride"];
	        this.vendorOverride = source["vendorOverride"];
	        this.observedName = source["observedName"];
	        this.nameSource = source["nameSource"];
	        this.uplinkParent = source["uplinkParent"];
	        this.uplinkPort = source["uplinkPort"];
	        this.parked = source["parked"];
	        this.parkedNote = source["parkedNote"];
	        this.notifyOnReturn = source["notifyOnReturn"];
	        this.hopping = source["hopping"];
	        this.inBaseline = source["inBaseline"];
	        this.ignoreReliability = source["ignoreReliability"];
	        this.sharedIp = source["sharedIp"];
	        this.ipHistoryCount = source["ipHistoryCount"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class HostAnnotation {
	    key: string;
	    alias: string;
	    notes: string;
	    group: string;
	    color: string;
	    typeOverride: string;
	    vendorOverride?: string;
	    observedName?: string;
	    uplinkParent?: string;
	    uplinkPort?: string;
	    parked?: boolean;
	    // Go type: time
	    parkedAt?: any;
	    parkedNote?: string;
	    notifyOnReturn?: boolean;
	    hopping?: boolean;
	    ignoreReliability?: boolean;
	    // Go type: time
	    updatedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new HostAnnotation(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.alias = source["alias"];
	        this.notes = source["notes"];
	        this.group = source["group"];
	        this.color = source["color"];
	        this.typeOverride = source["typeOverride"];
	        this.vendorOverride = source["vendorOverride"];
	        this.observedName = source["observedName"];
	        this.uplinkParent = source["uplinkParent"];
	        this.uplinkPort = source["uplinkPort"];
	        this.parked = source["parked"];
	        this.parkedAt = this.convertValues(source["parkedAt"], null);
	        this.parkedNote = source["parkedNote"];
	        this.notifyOnReturn = source["notifyOnReturn"];
	        this.hopping = source["hopping"];
	        this.ignoreReliability = source["ignoreReliability"];
	        this.updatedAt = this.convertValues(source["updatedAt"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class IPDeviceEntry {
	    mac: string;
	    vendor?: string;
	    name?: string;
	    // Go type: time
	    firstSeen: any;
	    // Go type: time
	    lastSeen: any;
	    count: number;
	
	    static createFrom(source: any = {}) {
	        return new IPDeviceEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mac = source["mac"];
	        this.vendor = source["vendor"];
	        this.name = source["name"];
	        this.firstSeen = this.convertValues(source["firstSeen"], null);
	        this.lastSeen = this.convertValues(source["lastSeen"], null);
	        this.count = source["count"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class IPRecord {
	    ip: string;
	    shared?: boolean;
	    label?: string;
	    history?: IPDeviceEntry[];
	
	    static createFrom(source: any = {}) {
	        return new IPRecord(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ip = source["ip"];
	        this.shared = source["shared"];
	        this.label = source["label"];
	        this.history = this.convertValues(source["history"], IPDeviceEntry);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class MonitorStatus {
	    active: boolean;
	    sweeping: boolean;
	    cycle: number;
	    intervalSec: number;
	    graceCycles: number;
	    nextSweepSec: number;
	    baselineSet: boolean;
	    onlineCount: number;
	    newCount: number;
	    missingCount: number;
	    offlineCount: number;
	    parkedCount?: number;
	    changedCount: number;
	    unreadEvents: number;
	    // Go type: time
	    lastCycleAt?: any;
	    lastDurMs?: number;
	
	    static createFrom(source: any = {}) {
	        return new MonitorStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.active = source["active"];
	        this.sweeping = source["sweeping"];
	        this.cycle = source["cycle"];
	        this.intervalSec = source["intervalSec"];
	        this.graceCycles = source["graceCycles"];
	        this.nextSweepSec = source["nextSweepSec"];
	        this.baselineSet = source["baselineSet"];
	        this.onlineCount = source["onlineCount"];
	        this.newCount = source["newCount"];
	        this.missingCount = source["missingCount"];
	        this.offlineCount = source["offlineCount"];
	        this.parkedCount = source["parkedCount"];
	        this.changedCount = source["changedCount"];
	        this.unreadEvents = source["unreadEvents"];
	        this.lastCycleAt = this.convertValues(source["lastCycleAt"], null);
	        this.lastDurMs = source["lastDurMs"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class NetworkProfile {
	    id: string;
	    name: string;
	    description?: string;
	    adapterName?: string;
	    targets?: string;
	    exclude?: string;
	    scanProfile?: string;
	    portPreset?: string;
	    customPorts?: string;
	    timeoutMs?: number;
	    retries?: number;
	    concurrency?: number;
	    monitor: MonitorConfig;
	    loadLastOnStartup?: boolean;
	    autoScanOnStartup?: boolean;
	    // Go type: time
	    lastScanAt?: any;
	    hostCount?: number;
	
	    static createFrom(source: any = {}) {
	        return new NetworkProfile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.adapterName = source["adapterName"];
	        this.targets = source["targets"];
	        this.exclude = source["exclude"];
	        this.scanProfile = source["scanProfile"];
	        this.portPreset = source["portPreset"];
	        this.customPorts = source["customPorts"];
	        this.timeoutMs = source["timeoutMs"];
	        this.retries = source["retries"];
	        this.concurrency = source["concurrency"];
	        this.monitor = this.convertValues(source["monitor"], MonitorConfig);
	        this.loadLastOnStartup = source["loadLastOnStartup"];
	        this.autoScanOnStartup = source["autoScanOnStartup"];
	        this.lastScanAt = this.convertValues(source["lastScanAt"], null);
	        this.hostCount = source["hostCount"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PingSample {
	    seq: number;
	    ok: boolean;
	    rttMs: number;
	    ttl: number;
	
	    static createFrom(source: any = {}) {
	        return new PingSample(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.seq = source["seq"];
	        this.ok = source["ok"];
	        this.rttMs = source["rttMs"];
	        this.ttl = source["ttl"];
	    }
	}
	export class PingResult {
	    ip: string;
	    sent: number;
	    received: number;
	    lossPct: number;
	    minMs: number;
	    avgMs: number;
	    maxMs: number;
	    ttl: number;
	    samples: PingSample[];
	
	    static createFrom(source: any = {}) {
	        return new PingResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ip = source["ip"];
	        this.sent = source["sent"];
	        this.received = source["received"];
	        this.lossPct = source["lossPct"];
	        this.minMs = source["minMs"];
	        this.avgMs = source["avgMs"];
	        this.maxMs = source["maxMs"];
	        this.ttl = source["ttl"];
	        this.samples = this.convertValues(source["samples"], PingSample);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class ScanSummary {
	    targets: string;
	    cidr: string;
	    adapter: string;
	    profile: string;
	    // Go type: time
	    startedAt: any;
	    // Go type: time
	    finishedAt: any;
	    durationMs: number;
	    totalIps: number;
	    foundHosts: number;
	    duplicateMacs: number;
	    cancelled: boolean;
	    hosts: Host[];
	
	    static createFrom(source: any = {}) {
	        return new ScanSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.targets = source["targets"];
	        this.cidr = source["cidr"];
	        this.adapter = source["adapter"];
	        this.profile = source["profile"];
	        this.startedAt = this.convertValues(source["startedAt"], null);
	        this.finishedAt = this.convertValues(source["finishedAt"], null);
	        this.durationMs = source["durationMs"];
	        this.totalIps = source["totalIps"];
	        this.foundHosts = source["foundHosts"];
	        this.duplicateMacs = source["duplicateMacs"];
	        this.cancelled = source["cancelled"];
	        this.hosts = this.convertValues(source["hosts"], Host);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SavedSnapshot {
	    id: string;
	    name: string;
	    note?: string;
	    // Go type: time
	    createdAt: any;
	    hostCount: number;
	    cidr?: string;
	    summary: ScanSummary;
	
	    static createFrom(source: any = {}) {
	        return new SavedSnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.note = source["note"];
	        this.createdAt = this.convertValues(source["createdAt"], null);
	        this.hostCount = source["hostCount"];
	        this.cidr = source["cidr"];
	        this.summary = this.convertValues(source["summary"], ScanSummary);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ScanConfig {
	    profile: string;
	    cidr: string;
	    targets: string;
	    exclude: string;
	    adapterName: string;
	    timeoutMs: number;
	    retries: number;
	    concurrency: number;
	    portPreset: string;
	    customPorts: string;
	    useArp: boolean;
	    useIcmp: boolean;
	    useTcp: boolean;
	    useNetbios: boolean;
	    useMdns: boolean;
	    useSsdp: boolean;
	    resolveDns: boolean;
	    grabBanners: boolean;
	    filterVendor?: string;
	    filterType?: string;
	    aliveOnlyArp: boolean;
	    ports: number[];
	
	    static createFrom(source: any = {}) {
	        return new ScanConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.profile = source["profile"];
	        this.cidr = source["cidr"];
	        this.targets = source["targets"];
	        this.exclude = source["exclude"];
	        this.adapterName = source["adapterName"];
	        this.timeoutMs = source["timeoutMs"];
	        this.retries = source["retries"];
	        this.concurrency = source["concurrency"];
	        this.portPreset = source["portPreset"];
	        this.customPorts = source["customPorts"];
	        this.useArp = source["useArp"];
	        this.useIcmp = source["useIcmp"];
	        this.useTcp = source["useTcp"];
	        this.useNetbios = source["useNetbios"];
	        this.useMdns = source["useMdns"];
	        this.useSsdp = source["useSsdp"];
	        this.resolveDns = source["resolveDns"];
	        this.grabBanners = source["grabBanners"];
	        this.filterVendor = source["filterVendor"];
	        this.filterType = source["filterType"];
	        this.aliveOnlyArp = source["aliveOnlyArp"];
	        this.ports = source["ports"];
	    }
	}
	
	
	export class SubnetInfo {
	    cidr: string;
	    network: string;
	    broadcast: string;
	    mask: string;
	    wildcard: string;
	    firstUsable: string;
	    lastUsable: string;
	    totalIps: number;
	    usableHosts: number;
	    prefixLen: number;
	    isPrivate: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SubnetInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.cidr = source["cidr"];
	        this.network = source["network"];
	        this.broadcast = source["broadcast"];
	        this.mask = source["mask"];
	        this.wildcard = source["wildcard"];
	        this.firstUsable = source["firstUsable"];
	        this.lastUsable = source["lastUsable"];
	        this.totalIps = source["totalIps"];
	        this.usableHosts = source["usableHosts"];
	        this.prefixLen = source["prefixLen"];
	        this.isPrivate = source["isPrivate"];
	    }
	}

}

export namespace netdiag {
	
	export class DNSResult {
	    label: string;
	    server: string;
	    ok: boolean;
	    rttMs: number;
	    answers?: string[];
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new DNSResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.label = source["label"];
	        this.server = source["server"];
	        this.ok = source["ok"];
	        this.rttMs = source["rttMs"];
	        this.answers = source["answers"];
	        this.error = source["error"];
	    }
	}
	export class DNSReport {
	    domain: string;
	    fastest?: string;
	    consistent: boolean;
	    note?: string;
	    results: DNSResult[];
	
	    static createFrom(source: any = {}) {
	        return new DNSReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.domain = source["domain"];
	        this.fastest = source["fastest"];
	        this.consistent = source["consistent"];
	        this.note = source["note"];
	        this.results = this.convertValues(source["results"], DNSResult);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class TraceHop {
	    hop: number;
	    ip?: string;
	    hostname?: string;
	    rttMs?: number;
	    timedOut?: boolean;
	    isPrivate?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new TraceHop(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hop = source["hop"];
	        this.ip = source["ip"];
	        this.hostname = source["hostname"];
	        this.rttMs = source["rttMs"];
	        this.timedOut = source["timedOut"];
	        this.isPrivate = source["isPrivate"];
	    }
	}
	export class TraceResult {
	    target: string;
	    targetIp: string;
	    maxHops: number;
	    completed: boolean;
	    durationMs: number;
	    hops: TraceHop[];
	
	    static createFrom(source: any = {}) {
	        return new TraceResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.target = source["target"];
	        this.targetIp = source["targetIp"];
	        this.maxHops = source["maxHops"];
	        this.completed = source["completed"];
	        this.durationMs = source["durationMs"];
	        this.hops = this.convertValues(source["hops"], TraceHop);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace netfp {
	
	export class CustomCommand {
	    label: string;
	    command: string;
	
	    static createFrom(source: any = {}) {
	        return new CustomCommand(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.label = source["label"];
	        this.command = source["command"];
	    }
	}
	export class Detected {
	    id: string;
	    cidr: string;
	    gatewayIp: string;
	    gatewayMac: string;
	    ssid: string;
	    adapter: string;
	    known: boolean;
	    name: string;
	    keep: boolean;
	    notes: string;
	
	    static createFrom(source: any = {}) {
	        return new Detected(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.cidr = source["cidr"];
	        this.gatewayIp = source["gatewayIp"];
	        this.gatewayMac = source["gatewayMac"];
	        this.ssid = source["ssid"];
	        this.adapter = source["adapter"];
	        this.known = source["known"];
	        this.name = source["name"];
	        this.keep = source["keep"];
	        this.notes = source["notes"];
	    }
	}
	export class Record {
	    id: string;
	    name: string;
	    notes?: string;
	    keep: boolean;
	    cidr: string;
	    gatewayIp?: string;
	    gatewayMac?: string;
	    ssid?: string;
	    adapter?: string;
	    // Go type: time
	    firstSeen: any;
	    // Go type: time
	    lastSeen: any;
	    scanCount: number;
	    commands?: CustomCommand[];
	    devices?: Record<string, models.HostAnnotation>;
	
	    static createFrom(source: any = {}) {
	        return new Record(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.notes = source["notes"];
	        this.keep = source["keep"];
	        this.cidr = source["cidr"];
	        this.gatewayIp = source["gatewayIp"];
	        this.gatewayMac = source["gatewayMac"];
	        this.ssid = source["ssid"];
	        this.adapter = source["adapter"];
	        this.firstSeen = this.convertValues(source["firstSeen"], null);
	        this.lastSeen = this.convertValues(source["lastSeen"], null);
	        this.scanCount = source["scanCount"];
	        this.commands = this.convertValues(source["commands"], CustomCommand);
	        this.devices = this.convertValues(source["devices"], models.HostAnnotation, true);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace security {
	
	export class Finding {
	    severity: string;
	    category: string;
	    ip?: string;
	    name?: string;
	    port?: number;
	    title: string;
	    recommendation: string;
	
	    static createFrom(source: any = {}) {
	        return new Finding(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.severity = source["severity"];
	        this.category = source["category"];
	        this.ip = source["ip"];
	        this.name = source["name"];
	        this.port = source["port"];
	        this.title = source["title"];
	        this.recommendation = source["recommendation"];
	    }
	}
	export class PortMapping {
	    externalPort: number;
	    protocol: string;
	    internalClient: string;
	    internalPort: number;
	    enabled: boolean;
	    description?: string;
	    leaseDuration?: number;
	    risk: string;
	    note?: string;
	
	    static createFrom(source: any = {}) {
	        return new PortMapping(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.externalPort = source["externalPort"];
	        this.protocol = source["protocol"];
	        this.internalClient = source["internalClient"];
	        this.internalPort = source["internalPort"];
	        this.enabled = source["enabled"];
	        this.description = source["description"];
	        this.leaseDuration = source["leaseDuration"];
	        this.risk = source["risk"];
	        this.note = source["note"];
	    }
	}
	export class UPnPReport {
	    found: boolean;
	    location?: string;
	    routerName?: string;
	    externalIp?: string;
	    serviceType?: string;
	    mappings: PortMapping[];
	    note?: string;
	
	    static createFrom(source: any = {}) {
	        return new UPnPReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.found = source["found"];
	        this.location = source["location"];
	        this.routerName = source["routerName"];
	        this.externalIp = source["externalIp"];
	        this.serviceType = source["serviceType"];
	        this.mappings = this.convertValues(source["mappings"], PortMapping);
	        this.note = source["note"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class AuditReport {
	    // Go type: time
	    generatedAt: any;
	    hostCount: number;
	    score: number;
	    highCount: number;
	    mediumCount: number;
	    lowCount: number;
	    upnp: UPnPReport;
	    findings: Finding[];
	
	    static createFrom(source: any = {}) {
	        return new AuditReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.generatedAt = this.convertValues(source["generatedAt"], null);
	        this.hostCount = source["hostCount"];
	        this.score = source["score"];
	        this.highCount = source["highCount"];
	        this.mediumCount = source["mediumCount"];
	        this.lowCount = source["lowCount"];
	        this.upnp = this.convertValues(source["upnp"], UPnPReport);
	        this.findings = this.convertValues(source["findings"], Finding);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	

}

export namespace snmp {
	
	export class Interface {
	    index: number;
	    name: string;
	    speedBps?: number;
	    operUp: boolean;
	    mac?: string;
	
	    static createFrom(source: any = {}) {
	        return new Interface(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.name = source["name"];
	        this.speedBps = source["speedBps"];
	        this.operUp = source["operUp"];
	        this.mac = source["mac"];
	    }
	}
	export class Info {
	    ip: string;
	    version: string;
	    sysName?: string;
	    sysDescr?: string;
	    sysObjectId?: string;
	    sysUpTime?: string;
	    upTimeTicks?: number;
	    sysContact?: string;
	    sysLocation?: string;
	    pageCount?: number;
	    interfaces?: Interface[];
	    // Go type: time
	    checkedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new Info(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ip = source["ip"];
	        this.version = source["version"];
	        this.sysName = source["sysName"];
	        this.sysDescr = source["sysDescr"];
	        this.sysObjectId = source["sysObjectId"];
	        this.sysUpTime = source["sysUpTime"];
	        this.upTimeTicks = source["upTimeTicks"];
	        this.sysContact = source["sysContact"];
	        this.sysLocation = source["sysLocation"];
	        this.pageCount = source["pageCount"];
	        this.interfaces = this.convertValues(source["interfaces"], Interface);
	        this.checkedAt = this.convertValues(source["checkedAt"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace topology {
	
	export class Edge {
	    from: string;
	    to: string;
	    kind: string;
	    confidence?: string;
	    label?: string;
	    source?: string;
	
	    static createFrom(source: any = {}) {
	        return new Edge(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.from = source["from"];
	        this.to = source["to"];
	        this.kind = source["kind"];
	        this.confidence = source["confidence"];
	        this.label = source["label"];
	        this.source = source["source"];
	    }
	}
	export class Node {
	    id: string;
	    ip?: string;
	    subnet?: string;
	    mac?: string;
	    label: string;
	    hostname?: string;
	    vendor?: string;
	    deviceType: string;
	    tier: number;
	    monitorState?: string;
	    color?: string;
	    online: boolean;
	    isGateway?: boolean;
	    isSelf?: boolean;
	    duplicateMac?: boolean;
	    randomizedMac?: boolean;
	    synthetic?: boolean;
	    openPorts?: number[];
	    rttMs?: number;
	    reliabilityPct?: number;
	    watchTotal?: number;
	    uplinkParent?: string;
	    uplinkPort?: string;
	
	    static createFrom(source: any = {}) {
	        return new Node(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.ip = source["ip"];
	        this.subnet = source["subnet"];
	        this.mac = source["mac"];
	        this.label = source["label"];
	        this.hostname = source["hostname"];
	        this.vendor = source["vendor"];
	        this.deviceType = source["deviceType"];
	        this.tier = source["tier"];
	        this.monitorState = source["monitorState"];
	        this.color = source["color"];
	        this.online = source["online"];
	        this.isGateway = source["isGateway"];
	        this.isSelf = source["isSelf"];
	        this.duplicateMac = source["duplicateMac"];
	        this.randomizedMac = source["randomizedMac"];
	        this.synthetic = source["synthetic"];
	        this.openPorts = source["openPorts"];
	        this.rttMs = source["rttMs"];
	        this.reliabilityPct = source["reliabilityPct"];
	        this.watchTotal = source["watchTotal"];
	        this.uplinkParent = source["uplinkParent"];
	        this.uplinkPort = source["uplinkPort"];
	    }
	}
	export class Graph {
	    label?: string;
	    cidr?: string;
	    subnets?: string[];
	    gatewayIp?: string;
	    totalHosts: number;
	    onlineHosts: number;
	    infraCount: number;
	    dupMacCount: number;
	    verifiedLinks: number;
	    pinnedLinks: number;
	    logicalLinks: number;
	    nodes: Node[];
	    edges: Edge[];
	
	    static createFrom(source: any = {}) {
	        return new Graph(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.label = source["label"];
	        this.cidr = source["cidr"];
	        this.subnets = source["subnets"];
	        this.gatewayIp = source["gatewayIp"];
	        this.totalHosts = source["totalHosts"];
	        this.onlineHosts = source["onlineHosts"];
	        this.infraCount = source["infraCount"];
	        this.dupMacCount = source["dupMacCount"];
	        this.verifiedLinks = source["verifiedLinks"];
	        this.pinnedLinks = source["pinnedLinks"];
	        this.logicalLinks = source["logicalLinks"];
	        this.nodes = this.convertValues(source["nodes"], Node);
	        this.edges = this.convertValues(source["edges"], Edge);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace wlan {
	
	export class AccessPoint {
	    ssid: string;
	    hidden: boolean;
	    bssid: string;
	    vendor: string;
	    rssiDbm: number;
	    signalPct: number;
	    freqMHz: number;
	    band: string;
	    channel: number;
	    widthMHz: number;
	    phyType: string;
	    wifiGen: string;
	    security: string;
	    stationCount?: number;
	    channelUtilPct?: number;
	    hasBssLoad?: boolean;
	    isConnected?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AccessPoint(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ssid = source["ssid"];
	        this.hidden = source["hidden"];
	        this.bssid = source["bssid"];
	        this.vendor = source["vendor"];
	        this.rssiDbm = source["rssiDbm"];
	        this.signalPct = source["signalPct"];
	        this.freqMHz = source["freqMHz"];
	        this.band = source["band"];
	        this.channel = source["channel"];
	        this.widthMHz = source["widthMHz"];
	        this.phyType = source["phyType"];
	        this.wifiGen = source["wifiGen"];
	        this.security = source["security"];
	        this.stationCount = source["stationCount"];
	        this.channelUtilPct = source["channelUtilPct"];
	        this.hasBssLoad = source["hasBssLoad"];
	        this.isConnected = source["isConnected"];
	    }
	}
	export class ChannelStat {
	    band: string;
	    channel: number;
	    centerFreqMHz: number;
	    apCount: number;
	    overlapCount: number;
	    strongestRssi: number;
	    avgUtilPct: number;
	    congestionScore: number;
	    recommended: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ChannelStat(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.band = source["band"];
	        this.channel = source["channel"];
	        this.centerFreqMHz = source["centerFreqMHz"];
	        this.apCount = source["apCount"];
	        this.overlapCount = source["overlapCount"];
	        this.strongestRssi = source["strongestRssi"];
	        this.avgUtilPct = source["avgUtilPct"];
	        this.congestionScore = source["congestionScore"];
	        this.recommended = source["recommended"];
	    }
	}
	export class BandSummary {
	    band: string;
	    apCount: number;
	    recommendedChannel: number;
	    channels: ChannelStat[];
	
	    static createFrom(source: any = {}) {
	        return new BandSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.band = source["band"];
	        this.apCount = source["apCount"];
	        this.recommendedChannel = source["recommendedChannel"];
	        this.channels = this.convertValues(source["channels"], ChannelStat);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class RoamingEvent {
	    // Go type: time
	    timestamp: any;
	    ssid: string;
	    fromBssid: string;
	    toBssid: string;
	    fromChannel: number;
	    toChannel: number;
	    rssiDbm: number;
	
	    static createFrom(source: any = {}) {
	        return new RoamingEvent(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.timestamp = this.convertValues(source["timestamp"], null);
	        this.ssid = source["ssid"];
	        this.fromBssid = source["fromBssid"];
	        this.toBssid = source["toBssid"];
	        this.fromChannel = source["fromChannel"];
	        this.toChannel = source["toChannel"];
	        this.rssiDbm = source["rssiDbm"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class WLANConnection {
	    interfaceDesc: string;
	    ssid: string;
	    bssid: string;
	    vendor: string;
	    channel: number;
	    freqMHz: number;
	    band: string;
	    widthMHz: number;
	    rssiDbm: number;
	    signalPct: number;
	    rxRateMbps: number;
	    txRateMbps: number;
	    phyType: string;
	    wifiGen: string;
	    security: string;
	
	    static createFrom(source: any = {}) {
	        return new WLANConnection(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.interfaceDesc = source["interfaceDesc"];
	        this.ssid = source["ssid"];
	        this.bssid = source["bssid"];
	        this.vendor = source["vendor"];
	        this.channel = source["channel"];
	        this.freqMHz = source["freqMHz"];
	        this.band = source["band"];
	        this.widthMHz = source["widthMHz"];
	        this.rssiDbm = source["rssiDbm"];
	        this.signalPct = source["signalPct"];
	        this.rxRateMbps = source["rxRateMbps"];
	        this.txRateMbps = source["txRateMbps"];
	        this.phyType = source["phyType"];
	        this.wifiGen = source["wifiGen"];
	        this.security = source["security"];
	    }
	}
	export class WLANInterface {
	    guid: string;
	    description: string;
	    state: string;
	
	    static createFrom(source: any = {}) {
	        return new WLANInterface(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.guid = source["guid"];
	        this.description = source["description"];
	        this.state = source["state"];
	    }
	}
	export class ScanReport {
	    // Go type: time
	    timestamp: any;
	    interfaces: WLANInterface[];
	    activeInterface: string;
	    connection?: WLANConnection;
	    accessPoints: AccessPoint[];
	    bands: BandSummary[];
	    permissionDenied?: boolean;
	    permissionMessage?: string;
	    errorMessage?: string;
	    durationMs: number;
	
	    static createFrom(source: any = {}) {
	        return new ScanReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.timestamp = this.convertValues(source["timestamp"], null);
	        this.interfaces = this.convertValues(source["interfaces"], WLANInterface);
	        this.activeInterface = source["activeInterface"];
	        this.connection = this.convertValues(source["connection"], WLANConnection);
	        this.accessPoints = this.convertValues(source["accessPoints"], AccessPoint);
	        this.bands = this.convertValues(source["bands"], BandSummary);
	        this.permissionDenied = source["permissionDenied"];
	        this.permissionMessage = source["permissionMessage"];
	        this.errorMessage = source["errorMessage"];
	        this.durationMs = source["durationMs"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	

}

