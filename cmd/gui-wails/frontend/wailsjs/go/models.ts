export namespace eventrules {
	
	export class Action {
	    type: string;
	    value?: number;
	    allowNegative: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Action(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.value = source["value"];
	        this.allowNegative = source["allowNegative"];
	    }
	}
	export class ConditionResult {
	    label: string;
	    passed: boolean;
	    detail?: string;
	
	    static createFrom(source: any = {}) {
	        return new ConditionResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.label = source["label"];
	        this.passed = source["passed"];
	        this.detail = source["detail"];
	    }
	}
	export class Match {
	    text?: string;
	    textMode?: string;
	    giftName?: string;
	    minQuantity?: number;
	    guardLevel?: number;
	    minAmount?: number;
	    interactType?: number;
	
	    static createFrom(source: any = {}) {
	        return new Match(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.text = source["text"];
	        this.textMode = source["textMode"];
	        this.giftName = source["giftName"];
	        this.minQuantity = source["minQuantity"];
	        this.guardLevel = source["guardLevel"];
	        this.minAmount = source["minAmount"];
	        this.interactType = source["interactType"];
	    }
	}
	export class UserFilter {
	    enabled: boolean;
	    uids?: number[];
	
	    static createFrom(source: any = {}) {
	        return new UserFilter(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.uids = source["uids"];
	    }
	}
	export class Rule {
	    id: string;
	    title: string;
	    enabled: boolean;
	    event: string;
	    userFilter: UserFilter;
	    match: Match;
	    action: Action;
	
	    static createFrom(source: any = {}) {
	        return new Rule(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.enabled = source["enabled"];
	        this.event = source["event"];
	        this.userFilter = this.convertValues(source["userFilter"], UserFilter);
	        this.match = this.convertValues(source["match"], Match);
	        this.action = this.convertValues(source["action"], Action);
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
	export class Document {
	    schemaVersion: number;
	    rules: Rule[];
	
	    static createFrom(source: any = {}) {
	        return new Document(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.schemaVersion = source["schemaVersion"];
	        this.rules = this.convertValues(source["rules"], Rule);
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
	
	
	export class TestInput {
	    uid: number;
	    uname?: string;
	    text?: string;
	    giftName?: string;
	    blindGiftName?: string;
	    quantity?: number;
	    guardLevel?: number;
	    amount?: number;
	    interactType?: number;
	    current?: number;
	
	    static createFrom(source: any = {}) {
	        return new TestInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.uid = source["uid"];
	        this.uname = source["uname"];
	        this.text = source["text"];
	        this.giftName = source["giftName"];
	        this.blindGiftName = source["blindGiftName"];
	        this.quantity = source["quantity"];
	        this.guardLevel = source["guardLevel"];
	        this.amount = source["amount"];
	        this.interactType = source["interactType"];
	        this.current = source["current"];
	    }
	}
	export class TestResult {
	    matched: boolean;
	    conditions: ConditionResult[];
	    valueBefore: number;
	    valueAfter: number;
	    delta: number;
	    multiplier: number;
	
	    static createFrom(source: any = {}) {
	        return new TestResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.matched = source["matched"];
	        this.conditions = this.convertValues(source["conditions"], ConditionResult);
	        this.valueBefore = source["valueBefore"];
	        this.valueAfter = source["valueAfter"];
	        this.delta = source["delta"];
	        this.multiplier = source["multiplier"];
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

export namespace live {
	
	export class AuthView {
	    phase: string;
	    qrImage: string;
	    message: string;
	    uname: string;
	    uid: number;
	    expiresAt: string;
	
	    static createFrom(source: any = {}) {
	        return new AuthView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.phase = source["phase"];
	        this.qrImage = source["qrImage"];
	        this.message = source["message"];
	        this.uname = source["uname"];
	        this.uid = source["uid"];
	        this.expiresAt = source["expiresAt"];
	    }
	}

}

export namespace main {
	
	export class AppInfo {
	    name: string;
	    version: string;
	    isElevated: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AppInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.version = source["version"];
	        this.isElevated = source["isElevated"];
	    }
	}
	export class BaseUpdateView {
	    currentVersion: string;
	    latestVersion: string;
	    latestStability: string;
	    currentIsBeta: boolean;
	    currentYanked: boolean;
	    rollbackRequired: boolean;
	    rollbackTargetVersion: string;
	    updateAvailable: boolean;
	    ignored: boolean;
	    writable: boolean;
	    readOnlyReason: string;
	    staged: boolean;
	    stagedVersion: string;
	    changelog: string;
	    size: number;
	    assetId: string;
	
	    static createFrom(source: any = {}) {
	        return new BaseUpdateView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.currentVersion = source["currentVersion"];
	        this.latestVersion = source["latestVersion"];
	        this.latestStability = source["latestStability"];
	        this.currentIsBeta = source["currentIsBeta"];
	        this.currentYanked = source["currentYanked"];
	        this.rollbackRequired = source["rollbackRequired"];
	        this.rollbackTargetVersion = source["rollbackTargetVersion"];
	        this.updateAvailable = source["updateAvailable"];
	        this.ignored = source["ignored"];
	        this.writable = source["writable"];
	        this.readOnlyReason = source["readOnlyReason"];
	        this.staged = source["staged"];
	        this.stagedVersion = source["stagedVersion"];
	        this.changelog = source["changelog"];
	        this.size = source["size"];
	        this.assetId = source["assetId"];
	    }
	}
	export class EventRuleEditorView {
	    available: boolean;
	    path: string;
	    resultTitle: string;
	    resultUnit: string;
	    defaultValue: number;
	    applied: eventrules.Document;
	    draft: eventrules.Document;
	    dirty: boolean;
	    errors: string[];
	    warnings: string[];
	    draftSavedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new EventRuleEditorView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.available = source["available"];
	        this.path = source["path"];
	        this.resultTitle = source["resultTitle"];
	        this.resultUnit = source["resultUnit"];
	        this.defaultValue = source["defaultValue"];
	        this.applied = this.convertValues(source["applied"], eventrules.Document);
	        this.draft = this.convertValues(source["draft"], eventrules.Document);
	        this.dirty = source["dirty"];
	        this.errors = source["errors"];
	        this.warnings = source["warnings"];
	        this.draftSavedAt = source["draftSavedAt"];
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
	export class EventRuleImportFile {
	    cancelled: boolean;
	    path: string;
	    content: string;
	
	    static createFrom(source: any = {}) {
	        return new EventRuleImportFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.cancelled = source["cancelled"];
	        this.path = source["path"];
	        this.content = source["content"];
	    }
	}
	export class InstallablePluginView {
	    name: string;
	    displayName: string;
	    version: string;
	    stability: string;
	    compatible: boolean;
	    requiresBaseUpdate: boolean;
	    minBaseVersion: string;
	    incompatReason: string;
	    changelog: string;
	    size: number;
	    assetId: string;
	    licenseRequired: boolean;
	    purchaseUrl: string;
	    consoleUrl?: string;
	
	    static createFrom(source: any = {}) {
	        return new InstallablePluginView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.displayName = source["displayName"];
	        this.version = source["version"];
	        this.stability = source["stability"];
	        this.compatible = source["compatible"];
	        this.requiresBaseUpdate = source["requiresBaseUpdate"];
	        this.minBaseVersion = source["minBaseVersion"];
	        this.incompatReason = source["incompatReason"];
	        this.changelog = source["changelog"];
	        this.size = source["size"];
	        this.assetId = source["assetId"];
	        this.licenseRequired = source["licenseRequired"];
	        this.purchaseUrl = source["purchaseUrl"];
	        this.consoleUrl = source["consoleUrl"];
	    }
	}
	export class LiveEventView {
	    schemaVersion: number;
	    id: string;
	    kind: string;
	    ts: string;
	    uid: number;
	    uname: string;
	    face?: string;
	    data: Record<string, any>;
	
	    static createFrom(source: any = {}) {
	        return new LiveEventView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.schemaVersion = source["schemaVersion"];
	        this.id = source["id"];
	        this.kind = source["kind"];
	        this.ts = source["ts"];
	        this.uid = source["uid"];
	        this.uname = source["uname"];
	        this.face = source["face"];
	        this.data = source["data"];
	    }
	}
	export class LiveConnectionView {
	    state: string;
	    room: string;
	    realRoom: number;
	    anchorUid: number;
	    lastConnectedAt: string;
	    lastErrorCode: string;
	    statusDetail: string;
	    popularity: number;
	    reconnectCount: number;
	    terminal: boolean;
	    lastEventKind: string;
	    lastEventAt: string;
	    events: LiveEventView[];
	
	    static createFrom(source: any = {}) {
	        return new LiveConnectionView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = source["state"];
	        this.room = source["room"];
	        this.realRoom = source["realRoom"];
	        this.anchorUid = source["anchorUid"];
	        this.lastConnectedAt = source["lastConnectedAt"];
	        this.lastErrorCode = source["lastErrorCode"];
	        this.statusDetail = source["statusDetail"];
	        this.popularity = source["popularity"];
	        this.reconnectCount = source["reconnectCount"];
	        this.terminal = source["terminal"];
	        this.lastEventKind = source["lastEventKind"];
	        this.lastEventAt = source["lastEventAt"];
	        this.events = this.convertValues(source["events"], LiveEventView);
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
	
	export class LiveView {
	    enabled: boolean;
	    room: string;
	    credentialConfigured: boolean;
	    status: string;
	    connectionState: string;
	    realRoom: number;
	    anchorUid: number;
	    lastConnectedAt: string;
	    lastErrorCode: string;
	    statusDetail: string;
	    popularity: number;
	    reconnectCount: number;
	    terminal: boolean;
	    lastEventKind: string;
	    lastEventAt: string;
	    events: LiveEventView[];
	
	    static createFrom(source: any = {}) {
	        return new LiveView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.room = source["room"];
	        this.credentialConfigured = source["credentialConfigured"];
	        this.status = source["status"];
	        this.connectionState = source["connectionState"];
	        this.realRoom = source["realRoom"];
	        this.anchorUid = source["anchorUid"];
	        this.lastConnectedAt = source["lastConnectedAt"];
	        this.lastErrorCode = source["lastErrorCode"];
	        this.statusDetail = source["statusDetail"];
	        this.popularity = source["popularity"];
	        this.reconnectCount = source["reconnectCount"];
	        this.terminal = source["terminal"];
	        this.lastEventKind = source["lastEventKind"];
	        this.lastEventAt = source["lastEventAt"];
	        this.events = this.convertValues(source["events"], LiveEventView);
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
	export class PluginFileView {
	    path: string;
	    label: string;
	    description: string;
	    reloadCommand: string;
	    content: string;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new PluginFileView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.label = source["label"];
	        this.description = source["description"];
	        this.reloadCommand = source["reloadCommand"];
	        this.content = source["content"];
	        this.error = source["error"];
	    }
	}
	export class PluginRuntimeStats {
	    eventsSent: number;
	    eventsDropped: number;
	    queueDepth: number;
	    queueCapacity: number;
	    avgWriteLatencyMs: number;
	    lastHeartbeatAt: string;
	    heartbeatFailures: number;
	    heartbeatsSent: number;
	    heartbeatsAcked: number;
	    restartCount: number;
	
	    static createFrom(source: any = {}) {
	        return new PluginRuntimeStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.eventsSent = source["eventsSent"];
	        this.eventsDropped = source["eventsDropped"];
	        this.queueDepth = source["queueDepth"];
	        this.queueCapacity = source["queueCapacity"];
	        this.avgWriteLatencyMs = source["avgWriteLatencyMs"];
	        this.lastHeartbeatAt = source["lastHeartbeatAt"];
	        this.heartbeatFailures = source["heartbeatFailures"];
	        this.heartbeatsSent = source["heartbeatsSent"];
	        this.heartbeatsAcked = source["heartbeatsAcked"];
	        this.restartCount = source["restartCount"];
	    }
	}
	export class PluginLicenseStatus {
	    state: string;
	    maskedKey?: string;
	    activatedAt?: string;
	    unbindAvailableAt?: string;
	    message?: string;
	
	    static createFrom(source: any = {}) {
	        return new PluginLicenseStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = source["state"];
	        this.maskedKey = source["maskedKey"];
	        this.activatedAt = source["activatedAt"];
	        this.unbindAvailableAt = source["unbindAvailableAt"];
	        this.message = source["message"];
	    }
	}
	export class PluginView {
	    name: string;
	    displayName: string;
	    version: string;
	    enabled: boolean;
	    running: boolean;
	    crashed: boolean;
	    status: string;
	    lastError: string;
	    subscribe: string[];
	    permissions?: Record<string, boolean>;
	    minBaseVersion?: string;
	    license?: plugin.LicenseConfig;
	    licenseState?: PluginLicenseStatus;
	    configSchema: Record<string, any>;
	    actions: plugin.Action[];
	    statusFields: plugin.StatusField[];
	    editableFiles: plugin.EditableFile[];
	    state: Record<string, any>;
	    stats: PluginRuntimeStats;
	
	    static createFrom(source: any = {}) {
	        return new PluginView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.displayName = source["displayName"];
	        this.version = source["version"];
	        this.enabled = source["enabled"];
	        this.running = source["running"];
	        this.crashed = source["crashed"];
	        this.status = source["status"];
	        this.lastError = source["lastError"];
	        this.subscribe = source["subscribe"];
	        this.permissions = source["permissions"];
	        this.minBaseVersion = source["minBaseVersion"];
	        this.license = this.convertValues(source["license"], plugin.LicenseConfig);
	        this.licenseState = this.convertValues(source["licenseState"], PluginLicenseStatus);
	        this.configSchema = source["configSchema"];
	        this.actions = this.convertValues(source["actions"], plugin.Action);
	        this.statusFields = this.convertValues(source["statusFields"], plugin.StatusField);
	        this.editableFiles = this.convertValues(source["editableFiles"], plugin.EditableFile);
	        this.state = source["state"];
	        this.stats = this.convertValues(source["stats"], PluginRuntimeStats);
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
	export class PluginDetail {
	    plugin: PluginView;
	    config: Record<string, any>;
	    files: PluginFileView[];
	    configError: string;
	    eventRules?: EventRuleEditorView;
	    onboarding?: plugin.OnboardingGuide;
	
	    static createFrom(source: any = {}) {
	        return new PluginDetail(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.plugin = this.convertValues(source["plugin"], PluginView);
	        this.config = source["config"];
	        this.files = this.convertValues(source["files"], PluginFileView);
	        this.configError = source["configError"];
	        this.eventRules = this.convertValues(source["eventRules"], EventRuleEditorView);
	        this.onboarding = this.convertValues(source["onboarding"], plugin.OnboardingGuide);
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
	
	
	
	export class PluginUpdateView {
	    name: string;
	    displayName: string;
	    currentVersion: string;
	    latestVersion: string;
	    latestStability: string;
	    currentIsBeta: boolean;
	    currentYanked: boolean;
	    rollbackRequired: boolean;
	    rollbackTargetVersion: string;
	    updateAvailable: boolean;
	    compatible: boolean;
	    requiresBaseUpdate: boolean;
	    minBaseVersion: string;
	    incompatReason: string;
	    changelog: string;
	    size: number;
	    assetId: string;
	    licenseRequired: boolean;
	    purchaseUrl: string;
	    consoleUrl?: string;
	
	    static createFrom(source: any = {}) {
	        return new PluginUpdateView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.displayName = source["displayName"];
	        this.currentVersion = source["currentVersion"];
	        this.latestVersion = source["latestVersion"];
	        this.latestStability = source["latestStability"];
	        this.currentIsBeta = source["currentIsBeta"];
	        this.currentYanked = source["currentYanked"];
	        this.rollbackRequired = source["rollbackRequired"];
	        this.rollbackTargetVersion = source["rollbackTargetVersion"];
	        this.updateAvailable = source["updateAvailable"];
	        this.compatible = source["compatible"];
	        this.requiresBaseUpdate = source["requiresBaseUpdate"];
	        this.minBaseVersion = source["minBaseVersion"];
	        this.incompatReason = source["incompatReason"];
	        this.changelog = source["changelog"];
	        this.size = source["size"];
	        this.assetId = source["assetId"];
	        this.licenseRequired = source["licenseRequired"];
	        this.purchaseUrl = source["purchaseUrl"];
	        this.consoleUrl = source["consoleUrl"];
	    }
	}
	
	export class Snapshot {
	    app: AppInfo;
	    pluginsDir: string;
	    auth: live.AuthView;
	    live: LiveView;
	    plugins: PluginView[];
	    logs: string[];
	
	    static createFrom(source: any = {}) {
	        return new Snapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.app = this.convertValues(source["app"], AppInfo);
	        this.pluginsDir = source["pluginsDir"];
	        this.auth = this.convertValues(source["auth"], live.AuthView);
	        this.live = this.convertValues(source["live"], LiveView);
	        this.plugins = this.convertValues(source["plugins"], PluginView);
	        this.logs = source["logs"];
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
	export class SimulationResult {
	    message: string;
	    targets: string[];
	    snapshot: Snapshot;
	
	    static createFrom(source: any = {}) {
	        return new SimulationResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.message = source["message"];
	        this.targets = source["targets"];
	        this.snapshot = this.convertValues(source["snapshot"], Snapshot);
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
	export class SimulatorRequest {
	    kind: string;
	    text?: string;
	    uid?: number;
	    uname?: string;
	    face?: string;
	    giftName?: string;
	    blindGiftName?: string;
	    quantity?: number;
	    unitPrice?: number;
	    guardLevel?: number;
	    amount?: number;
	    interactType?: number;
	
	    static createFrom(source: any = {}) {
	        return new SimulatorRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.text = source["text"];
	        this.uid = source["uid"];
	        this.uname = source["uname"];
	        this.face = source["face"];
	        this.giftName = source["giftName"];
	        this.blindGiftName = source["blindGiftName"];
	        this.quantity = source["quantity"];
	        this.unitPrice = source["unitPrice"];
	        this.guardLevel = source["guardLevel"];
	        this.amount = source["amount"];
	        this.interactType = source["interactType"];
	    }
	}
	
	export class UpdateStateView {
	    checking: boolean;
	    checkedAt: string;
	    lastError: string;
	    keyConfigured: boolean;
	    autoCheckOnStartup: boolean;
	    allowFallbackMirror: boolean;
	    channel: string;
	    forceRollbackRequired: boolean;
	    base: BaseUpdateView;
	    plugins: Record<string, PluginUpdateView>;
	    installablePlugins: InstallablePluginView[];
	
	    static createFrom(source: any = {}) {
	        return new UpdateStateView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.checking = source["checking"];
	        this.checkedAt = source["checkedAt"];
	        this.lastError = source["lastError"];
	        this.keyConfigured = source["keyConfigured"];
	        this.autoCheckOnStartup = source["autoCheckOnStartup"];
	        this.allowFallbackMirror = source["allowFallbackMirror"];
	        this.channel = source["channel"];
	        this.forceRollbackRequired = source["forceRollbackRequired"];
	        this.base = this.convertValues(source["base"], BaseUpdateView);
	        this.plugins = this.convertValues(source["plugins"], PluginUpdateView, true);
	        this.installablePlugins = this.convertValues(source["installablePlugins"], InstallablePluginView);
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

export namespace plugin {
	
	export class ActionInput {
	    type: string;
	    label: string;
	    placeholder?: string;
	    min?: number;
	    max?: number;
	
	    static createFrom(source: any = {}) {
	        return new ActionInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.label = source["label"];
	        this.placeholder = source["placeholder"];
	        this.min = source["min"];
	        this.max = source["max"];
	    }
	}
	export class Action {
	    id: string;
	    label: string;
	    description?: string;
	    confirm?: boolean;
	    input?: ActionInput;
	
	    static createFrom(source: any = {}) {
	        return new Action(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.description = source["description"];
	        this.confirm = source["confirm"];
	        this.input = this.convertValues(source["input"], ActionInput);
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
	
	export class EditableFile {
	    path: string;
	    label: string;
	    description?: string;
	    reloadCommand?: string;
	
	    static createFrom(source: any = {}) {
	        return new EditableFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.label = source["label"];
	        this.description = source["description"];
	        this.reloadCommand = source["reloadCommand"];
	    }
	}
	export class LicenseConfig {
	    required: boolean;
	    purchaseUrl?: string;
	    consoleUrl?: string;
	
	    static createFrom(source: any = {}) {
	        return new LicenseConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.required = source["required"];
	        this.purchaseUrl = source["purchaseUrl"];
	        this.consoleUrl = source["consoleUrl"];
	    }
	}
	export class OnboardingStep {
	    id: string;
	    targetId: string;
	    tab?: string;
	    title: string;
	    content: string;
	    tip?: string;
	    preferredSide?: string;
	
	    static createFrom(source: any = {}) {
	        return new OnboardingStep(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.targetId = source["targetId"];
	        this.tab = source["tab"];
	        this.title = source["title"];
	        this.content = source["content"];
	        this.tip = source["tip"];
	        this.preferredSide = source["preferredSide"];
	    }
	}
	export class OnboardingGuide {
	    version: number;
	    badge?: string;
	    title?: string;
	    steps: OnboardingStep[];
	
	    static createFrom(source: any = {}) {
	        return new OnboardingGuide(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.badge = source["badge"];
	        this.title = source["title"];
	        this.steps = this.convertValues(source["steps"], OnboardingStep);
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
	
	export class StatusField {
	    key: string;
	    label: string;
	    values?: Record<string, string>;
	
	    static createFrom(source: any = {}) {
	        return new StatusField(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.label = source["label"];
	        this.values = source["values"];
	    }
	}

}

