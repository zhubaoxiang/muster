export namespace model {
	
	export class Asset {
	    id: number;
	    host: string;
	    port: number;
	    scheme: string;
	    status: number;
	    title: string;
	    server: string;
	    fingerprint: string[];
	    taskId: string;
	    // Go type: time
	    firstSeen: any;
	    // Go type: time
	    lastSeen: any;
	
	    static createFrom(source: any = {}) {
	        return new Asset(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.scheme = source["scheme"];
	        this.status = source["status"];
	        this.title = source["title"];
	        this.server = source["server"];
	        this.fingerprint = source["fingerprint"];
	        this.taskId = source["taskId"];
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
	export class AssetChange {
	    id: number;
	    taskId: string;
	    changeType: string;
	    host: string;
	    port: number;
	    scheme: string;
	    detail: string;
	    // Go type: time
	    detectedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new AssetChange(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.taskId = source["taskId"];
	        this.changeType = source["changeType"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.scheme = source["scheme"];
	        this.detail = source["detail"];
	        this.detectedAt = this.convertValues(source["detectedAt"], null);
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
	export class PortInfo {
	    port: number;
	    name: string;
	
	    static createFrom(source: any = {}) {
	        return new PortInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.port = source["port"];
	        this.name = source["name"];
	    }
	}
	export class BuiltinPorts {
	    fast: PortInfo[];
	    deep: PortInfo[];
	
	    static createFrom(source: any = {}) {
	        return new BuiltinPorts(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.fast = this.convertValues(source["fast"], PortInfo);
	        this.deep = this.convertValues(source["deep"], PortInfo);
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
	export class CleanupOptions {
	    olderThanDays: number;
	    removeOffline: boolean;
	
	    static createFrom(source: any = {}) {
	        return new CleanupOptions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.olderThanDays = source["olderThanDays"];
	        this.removeOffline = source["removeOffline"];
	    }
	}
	export class CleanupResult {
	    tasks: number;
	    changes: number;
	    offlineAssets: number;
	
	    static createFrom(source: any = {}) {
	        return new CleanupResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tasks = source["tasks"];
	        this.changes = source["changes"];
	        this.offlineAssets = source["offlineAssets"];
	    }
	}
	export class DataInfo {
	    path: string;
	    sizeBytes: number;
	
	    static createFrom(source: any = {}) {
	        return new DataInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.sizeBytes = source["sizeBytes"];
	    }
	}
	export class ImportResult {
	    file: string;
	    targets: string[];
	    total: number;
	    skipped: string[];
	
	    static createFrom(source: any = {}) {
	        return new ImportResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.file = source["file"];
	        this.targets = source["targets"];
	        this.total = source["total"];
	        this.skipped = source["skipped"];
	    }
	}
	
	export class PortSelection {
	    disabled: number[];
	    extra: PortInfo[];
	
	    static createFrom(source: any = {}) {
	        return new PortSelection(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.disabled = source["disabled"];
	        this.extra = this.convertValues(source["extra"], PortInfo);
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
	export class ScanRequest {
	    targets: string[];
	    ports: number[];
	    concurrency: number;
	    allowPublic: boolean;
	    mode: string;
	    fullRange: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ScanRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.targets = source["targets"];
	        this.ports = source["ports"];
	        this.concurrency = source["concurrency"];
	        this.allowPublic = source["allowPublic"];
	        this.mode = source["mode"];
	        this.fullRange = source["fullRange"];
	    }
	}
	export class Settings {
	    whitelist: string;
	    allowPublic: boolean;
	    maxRate: number;
	    theme: string;
	    defaultMode: string;
	    defaultConcurrency: number;
	    defaultPorts: string;
	    fastPorts: PortSelection;
	    deepPorts: PortSelection;
	    closeToTray: boolean;
	    notifyOnFinish: boolean;
	    autoStart: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.whitelist = source["whitelist"];
	        this.allowPublic = source["allowPublic"];
	        this.maxRate = source["maxRate"];
	        this.theme = source["theme"];
	        this.defaultMode = source["defaultMode"];
	        this.defaultConcurrency = source["defaultConcurrency"];
	        this.defaultPorts = source["defaultPorts"];
	        this.fastPorts = this.convertValues(source["fastPorts"], PortSelection);
	        this.deepPorts = this.convertValues(source["deepPorts"], PortSelection);
	        this.closeToTray = source["closeToTray"];
	        this.notifyOnFinish = source["notifyOnFinish"];
	        this.autoStart = source["autoStart"];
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
	export class TaskMeta {
	    taskId: string;
	    mode: string;
	    fullRange: boolean;
	    portCount: number;
	    hostsAlive: number;
	    portsOpen: number;
	    assetsFound: number;
	    // Go type: time
	    startedAt: any;
	    // Go type: time
	    finishedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new TaskMeta(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.taskId = source["taskId"];
	        this.mode = source["mode"];
	        this.fullRange = source["fullRange"];
	        this.portCount = source["portCount"];
	        this.hostsAlive = source["hostsAlive"];
	        this.portsOpen = source["portsOpen"];
	        this.assetsFound = source["assetsFound"];
	        this.startedAt = this.convertValues(source["startedAt"], null);
	        this.finishedAt = this.convertValues(source["finishedAt"], null);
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

