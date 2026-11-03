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

	    static createFrom(source: any = {}) {
	        return new AppInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.version = source["version"];
	    }
	}
	export class LiveEventView {
	    schemaVersion: number;
	    id: string;
	    kind: string;
	    ts: string;
	    uid: number;
	    uname: string;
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
	export class PluginView {
	    name: string;
	    version: string;
	    enabled: boolean;
	    running: boolean;
	    crashed: boolean;
	    status: string;
	    lastError: string;
	    subscribe: string[];
	    configSchema: Record<string, any>;
	    actions: plugin.Action[];
	    statusFields: plugin.StatusField[];
	    editableFiles: plugin.EditableFile[];
	    state: Record<string, any>;

	    static createFrom(source: any = {}) {
	        return new PluginView(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.version = source["version"];
	        this.enabled = source["enabled"];
	        this.running = source["running"];
	        this.crashed = source["crashed"];
	        this.status = source["status"];
	        this.lastError = source["lastError"];
	        this.subscribe = source["subscribe"];
	        this.configSchema = source["configSchema"];
	        this.actions = this.convertValues(source["actions"], plugin.Action);
	        this.statusFields = this.convertValues(source["statusFields"], plugin.StatusField);
	        this.editableFiles = this.convertValues(source["editableFiles"], plugin.EditableFile);
	        this.state = source["state"];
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

	    static createFrom(source: any = {}) {
	        return new PluginDetail(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.plugin = this.convertValues(source["plugin"], PluginView);
	        this.config = source["config"];
	        this.files = this.convertValues(source["files"], PluginFileView);
	        this.configError = source["configError"];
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

}

export namespace plugin {

	export class Action {
	    id: string;
	    label: string;
	    description?: string;
	    confirm?: boolean;

	    static createFrom(source: any = {}) {
	        return new Action(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.description = source["description"];
	        this.confirm = source["confirm"];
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

