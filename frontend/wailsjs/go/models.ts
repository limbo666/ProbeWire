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
	export class ScanConfig {
	    cidr: string;
	    adapterName: string;
	    timeoutMs: number;
	    concurrency: number;
	    useArp: boolean;
	    useIcmp: boolean;
	    useTcp: boolean;
	    resolveDns: boolean;
	    ports: number[];
	
	    static createFrom(source: any = {}) {
	        return new ScanConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.cidr = source["cidr"];
	        this.adapterName = source["adapterName"];
	        this.timeoutMs = source["timeoutMs"];
	        this.concurrency = source["concurrency"];
	        this.useArp = source["useArp"];
	        this.useIcmp = source["useIcmp"];
	        this.useTcp = source["useTcp"];
	        this.resolveDns = source["resolveDns"];
	        this.ports = source["ports"];
	    }
	}

}

