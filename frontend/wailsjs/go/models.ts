export namespace explain {
	
	export class Command {
	    label: string;
	    command: string;
	
	    static createFrom(source: any = {}) {
	        return new Command(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.label = source["label"];
	        this.command = source["command"];
	    }
	}
	export class KindInfo {
	    kind: string;
	    summary: string;
	    keyFields: string[];
	    pitfalls: string[];
	
	    static createFrom(source: any = {}) {
	        return new KindInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.summary = source["summary"];
	        this.keyFields = source["keyFields"];
	        this.pitfalls = source["pitfalls"];
	    }
	}

}

export namespace graph {
	
	export class Edge {
	    id: string;
	    source: string;
	    target: string;
	    type: string;
	    reason: string;
	
	    static createFrom(source: any = {}) {
	        return new Edge(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.source = source["source"];
	        this.target = source["target"];
	        this.type = source["type"];
	        this.reason = source["reason"];
	    }
	}
	export class Warning {
	    severity: string;
	    message: string;
	    hint?: string;
	
	    static createFrom(source: any = {}) {
	        return new Warning(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.severity = source["severity"];
	        this.message = source["message"];
	        this.hint = source["hint"];
	    }
	}
	export class Node {
	    id: string;
	    kind: string;
	    name: string;
	    namespace: string;
	    status?: string;
	    labels?: Record<string, string>;
	    missing?: boolean;
	    warnings?: Warning[];
	
	    static createFrom(source: any = {}) {
	        return new Node(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.kind = source["kind"];
	        this.name = source["name"];
	        this.namespace = source["namespace"];
	        this.status = source["status"];
	        this.labels = source["labels"];
	        this.missing = source["missing"];
	        this.warnings = this.convertValues(source["warnings"], Warning);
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
	export class Graph {
	    nodes: Node[];
	    edges: Edge[];
	    unreadable: string[];
	
	    static createFrom(source: any = {}) {
	        return new Graph(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.nodes = this.convertValues(source["nodes"], Node);
	        this.edges = this.convertValues(source["edges"], Edge);
	        this.unreadable = source["unreadable"];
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

export namespace kube {
	
	export class Action {
	    type: string;
	    kind: string;
	    namespace: string;
	    name: string;
	    replicas: number;
	
	    static createFrom(source: any = {}) {
	        return new Action(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.kind = source["kind"];
	        this.namespace = source["namespace"];
	        this.name = source["name"];
	        this.replicas = source["replicas"];
	    }
	}
	export class ActivityEntry {
	    id: number;
	    // Go type: time
	    time: any;
	    command: string;
	    ok: boolean;
	    summary: string;
	    output: string;
	    durationMs: number;
	    count: number;
	
	    static createFrom(source: any = {}) {
	        return new ActivityEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.time = this.convertValues(source["time"], null);
	        this.command = source["command"];
	        this.ok = source["ok"];
	        this.summary = source["summary"];
	        this.output = source["output"];
	        this.durationMs = source["durationMs"];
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
	export class ContextInfo {
	    name: string;
	    cluster: string;
	    namespace: string;
	    current: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ContextInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.cluster = source["cluster"];
	        this.namespace = source["namespace"];
	        this.current = source["current"];
	    }
	}
	export class Event {
	    type: string;
	    reason: string;
	    message: string;
	    count: number;
	    age: string;
	
	    static createFrom(source: any = {}) {
	        return new Event(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.reason = source["reason"];
	        this.message = source["message"];
	        this.count = source["count"];
	        this.age = source["age"];
	    }
	}
	export class LogOptions {
	    namespace: string;
	    pod: string;
	    container: string;
	    previous: boolean;
	    tailLines: number;
	
	    static createFrom(source: any = {}) {
	        return new LogOptions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.namespace = source["namespace"];
	        this.pod = source["pod"];
	        this.container = source["container"];
	        this.previous = source["previous"];
	        this.tailLines = source["tailLines"];
	    }
	}
	export class Plan {
	    planId: string;
	    summary: string;
	    explanation: string;
	    kubectl: string;
	    patch: string;
	    diff: string;
	    warnings: string[];
	    production: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Plan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.planId = source["planId"];
	        this.summary = source["summary"];
	        this.explanation = source["explanation"];
	        this.kubectl = source["kubectl"];
	        this.patch = source["patch"];
	        this.diff = source["diff"];
	        this.warnings = source["warnings"];
	        this.production = source["production"];
	    }
	}

}

export namespace main {
	
	export class ConnectResult {
	    context: string;
	    namespaces: string[];
	    production: boolean;
	    canListNamespaces: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ConnectResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.context = source["context"];
	        this.namespaces = source["namespaces"];
	        this.production = source["production"];
	        this.canListNamespaces = source["canListNamespaces"];
	    }
	}
	export class Details {
	    info: explain.KindInfo;
	    commands: explain.Command[];
	    events: kube.Event[];
	    yaml: string;
	    containers: string[];
	    actions: string[];
	
	    static createFrom(source: any = {}) {
	        return new Details(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.info = this.convertValues(source["info"], explain.KindInfo);
	        this.commands = this.convertValues(source["commands"], explain.Command);
	        this.events = this.convertValues(source["events"], kube.Event);
	        this.yaml = source["yaml"];
	        this.containers = source["containers"];
	        this.actions = source["actions"];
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

