export namespace model {
	
	export class AISettings {
	    enableLLM: boolean;
	    protocol: string;
	    endpoint: string;
	    model: string;
	    apiKey: string;
	    contextWindow: number;
	    maxTokens: number;
	    temperature: number;
	    timeoutS: number;
	
	    static createFrom(source: any = {}) {
	        return new AISettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enableLLM = source["enableLLM"];
	        this.protocol = source["protocol"];
	        this.endpoint = source["endpoint"];
	        this.model = source["model"];
	        this.apiKey = source["apiKey"];
	        this.contextWindow = source["contextWindow"];
	        this.maxTokens = source["maxTokens"];
	        this.temperature = source["temperature"];
	        this.timeoutS = source["timeoutS"];
	    }
	}
	export class AgentReport {
	    target: string;
	    summary: string;
	    level: string;
	    recommendation: string;
	    evidence: string[];
	    rounds: number;
	    model: string;
	    generatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new AgentReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.target = source["target"];
	        this.summary = source["summary"];
	        this.level = source["level"];
	        this.recommendation = source["recommendation"];
	        this.evidence = source["evidence"];
	        this.rounds = source["rounds"];
	        this.model = source["model"];
	        this.generatedAt = source["generatedAt"];
	    }
	}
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
	    group: string;
	    owner: string;
	    importance: string;
	    note: string;
	    riskLevel?: string;
	    riskTags?: string[];
	    aiScore: number;
	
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
	        this.group = source["group"];
	        this.owner = source["owner"];
	        this.importance = source["importance"];
	        this.note = source["note"];
	        this.riskLevel = source["riskLevel"];
	        this.riskTags = source["riskTags"];
	        this.aiScore = source["aiScore"];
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
	export class AssetMeta {
	    group: string;
	    owner: string;
	    importance: string;
	    note: string;
	
	    static createFrom(source: any = {}) {
	        return new AssetMeta(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.group = source["group"];
	        this.owner = source["owner"];
	        this.importance = source["importance"];
	        this.note = source["note"];
	    }
	}
	export class AssetPage {
	    items: Asset[];
	    total: number;
	    page: number;
	    pageSize: number;
	
	    static createFrom(source: any = {}) {
	        return new AssetPage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], Asset);
	        this.total = source["total"];
	        this.page = source["page"];
	        this.pageSize = source["pageSize"];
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
	export class AssetQuery {
	    keyword: string;
	    taskId: string;
	    protocol: string;
	    status: string;
	    sort: string;
	    page: number;
	    pageSize: number;
	
	    static createFrom(source: any = {}) {
	        return new AssetQuery(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.keyword = source["keyword"];
	        this.taskId = source["taskId"];
	        this.protocol = source["protocol"];
	        this.status = source["status"];
	        this.sort = source["sort"];
	        this.page = source["page"];
	        this.pageSize = source["pageSize"];
	    }
	}
	export class AssetRiskScore {
	    host: string;
	    port: number;
	    scheme: string;
	    score: number;
	    level: string;
	    reason: string;
	    advice: string;
	    evidence: string;
	    ruleLevel: string;
	    model: string;
	    scoredAt: string;
	
	    static createFrom(source: any = {}) {
	        return new AssetRiskScore(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.host = source["host"];
	        this.port = source["port"];
	        this.scheme = source["scheme"];
	        this.score = source["score"];
	        this.level = source["level"];
	        this.reason = source["reason"];
	        this.advice = source["advice"];
	        this.evidence = source["evidence"];
	        this.ruleLevel = source["ruleLevel"];
	        this.model = source["model"];
	        this.scoredAt = source["scoredAt"];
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
	export class DayCount {
	    day: string;
	    count: number;
	
	    static createFrom(source: any = {}) {
	        return new DayCount(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.day = source["day"];
	        this.count = source["count"];
	    }
	}
	export class NameCount {
	    name: string;
	    count: number;
	
	    static createFrom(source: any = {}) {
	        return new NameCount(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.count = source["count"];
	    }
	}
	export class DashboardStats {
	    totalAssets: number;
	    totalHosts: number;
	    totalPorts: number;
	    schemeDist: NameCount[];
	    topPorts: NameCount[];
	    topServers: NameCount[];
	    topGroups: NameCount[];
	    riskDist: NameCount[];
	    importanceDist: NameCount[];
	    changeTrend: DayCount[];
	    taskTrend: DayCount[];
	    recentChanges: number;
	
	    static createFrom(source: any = {}) {
	        return new DashboardStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.totalAssets = source["totalAssets"];
	        this.totalHosts = source["totalHosts"];
	        this.totalPorts = source["totalPorts"];
	        this.schemeDist = this.convertValues(source["schemeDist"], NameCount);
	        this.topPorts = this.convertValues(source["topPorts"], NameCount);
	        this.topServers = this.convertValues(source["topServers"], NameCount);
	        this.topGroups = this.convertValues(source["topGroups"], NameCount);
	        this.riskDist = this.convertValues(source["riskDist"], NameCount);
	        this.importanceDist = this.convertValues(source["importanceDist"], NameCount);
	        this.changeTrend = this.convertValues(source["changeTrend"], DayCount);
	        this.taskTrend = this.convertValues(source["taskTrend"], DayCount);
	        this.recentChanges = source["recentChanges"];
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
	export class LearnedRule {
	    id: number;
	    signal: string;
	    label: string;
	    confidence: number;
	    hits: number;
	    source: string;
	    createdAt: string;
	
	    static createFrom(source: any = {}) {
	        return new LearnedRule(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.signal = source["signal"];
	        this.label = source["label"];
	        this.confidence = source["confidence"];
	        this.hits = source["hits"];
	        this.source = source["source"];
	        this.createdAt = source["createdAt"];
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
	export class RiskFinding {
	    id: number;
	    host: string;
	    port: number;
	    scheme: string;
	    level: string;
	    title: string;
	    detail: string;
	    evidence: string;
	    tags: string[];
	
	    static createFrom(source: any = {}) {
	        return new RiskFinding(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.scheme = source["scheme"];
	        this.level = source["level"];
	        this.title = source["title"];
	        this.detail = source["detail"];
	        this.evidence = source["evidence"];
	        this.tags = source["tags"];
	    }
	}
	export class RiskSummary {
	    high: number;
	    medium: number;
	    low: number;
	    total: number;
	
	    static createFrom(source: any = {}) {
	        return new RiskSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.high = source["high"];
	        this.medium = source["medium"];
	        this.low = source["low"];
	        this.total = source["total"];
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
	export class ScheduleStatus {
	    enabled: boolean;
	    intervalH: number;
	    mode: string;
	    nextRun: string;
	    lastError: string;
	
	    static createFrom(source: any = {}) {
	        return new ScheduleStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.intervalH = source["intervalH"];
	        this.mode = source["mode"];
	        this.nextRun = source["nextRun"];
	        this.lastError = source["lastError"];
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
	    notifyOnChanges: boolean;
	    scheduleEnabled: boolean;
	    scheduleIntervalH: number;
	    scheduleMode: string;
	    ai: AISettings;
	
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
	        this.notifyOnChanges = source["notifyOnChanges"];
	        this.scheduleEnabled = source["scheduleEnabled"];
	        this.scheduleIntervalH = source["scheduleIntervalH"];
	        this.scheduleMode = source["scheduleMode"];
	        this.ai = this.convertValues(source["ai"], AISettings);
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

