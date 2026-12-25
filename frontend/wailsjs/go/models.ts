export namespace models {
	
	export class AdapterInfo {
	    name: string;
	    description: string;
	    type: string;
	    ip: string;
	    mask: string;
	    cidr: string;
	    gateway: string;
	    mac: string;
	    isUp: boolean;
	    isWireless: boolean;
	    hostCount: number;
	
	    static createFrom(source: any = {}) {
	        return new AdapterInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.description = source["description"];
	        this.type = source["type"];
	        this.ip = source["ip"];
	        this.mask = source["mask"];
	        this.cidr = source["cidr"];
	        this.gateway = source["gateway"];
	        this.mac = source["mac"];
	        this.isUp = source["isUp"];
	        this.isWireless = source["isWireless"];
	        this.hostCount = source["hostCount"];
	    }
	}
	export class AppSettings {
	    theme: string;
	    density: string;
	    defaultProfile: string;
	    lastTargets: string;
	    lastExclude: string;
	    ouiUpdatedAt: string;
	    ouiCount: number;
	    portableMode: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AppSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.theme = source["theme"];
	        this.density = source["density"];
	        this.defaultProfile = source["defaultProfile"];
	        this.lastTargets = source["lastTargets"];
	        this.lastExclude = source["lastExclude"];
	        this.ouiUpdatedAt = source["ouiUpdatedAt"];
	        this.ouiCount = source["ouiCount"];
	        this.portableMode = source["portableMode"];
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

