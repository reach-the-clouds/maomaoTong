export namespace model {
	
	export class Conversation {
	    deviceId: string;
	    nickname: string;
	    department: string;
	    online: boolean;
	    paired: boolean;
	    ip?: string;
	    port?: number;
	    lastMsg: string;
	    // Go type: time
	    lastTime: any;
	    unread: number;
	
	    static createFrom(source: any = {}) {
	        return new Conversation(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.deviceId = source["deviceId"];
	        this.nickname = source["nickname"];
	        this.department = source["department"];
	        this.online = source["online"];
	        this.paired = source["paired"];
	        this.ip = source["ip"];
	        this.port = source["port"];
	        this.lastMsg = source["lastMsg"];
	        this.lastTime = this.convertValues(source["lastTime"], null);
	        this.unread = source["unread"];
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
	export class Device {
	    id: string;
	    nickname: string;
	    department: string;
	    ip: string;
	    port: number;
	    online: boolean;
	    paired: boolean;
	    fingerprint?: string;
	    // Go type: time
	    lastSeen: any;
	
	    static createFrom(source: any = {}) {
	        return new Device(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.nickname = source["nickname"];
	        this.department = source["department"];
	        this.ip = source["ip"];
	        this.port = source["port"];
	        this.online = source["online"];
	        this.paired = source["paired"];
	        this.fingerprint = source["fingerprint"];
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
	export class Message {
	    id: number;
	    deviceId: string;
	    direction: string;
	    type: string;
	    content: string;
	    fileName?: string;
	    fileSize?: number;
	    transferId?: number;
	    tid?: string;
	    status: string;
	    // Go type: time
	    createdAt: any;
	
	    static createFrom(source: any = {}) {
	        return new Message(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.deviceId = source["deviceId"];
	        this.direction = source["direction"];
	        this.type = source["type"];
	        this.content = source["content"];
	        this.fileName = source["fileName"];
	        this.fileSize = source["fileSize"];
	        this.transferId = source["transferId"];
	        this.tid = source["tid"];
	        this.status = source["status"];
	        this.createdAt = this.convertValues(source["createdAt"], null);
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
	export class Settings {
	    deviceId: string;
	    username: string;
	    registered: boolean;
	    nickname: string;
	    department: string;
	    receiveDir: string;
	    port: number;
	    autoStart: boolean;
	    notify: boolean;
	    retainDays: number;
	    fingerprint?: string;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.deviceId = source["deviceId"];
	        this.username = source["username"];
	        this.registered = source["registered"];
	        this.nickname = source["nickname"];
	        this.department = source["department"];
	        this.receiveDir = source["receiveDir"];
	        this.port = source["port"];
	        this.autoStart = source["autoStart"];
	        this.notify = source["notify"];
	        this.retainDays = source["retainDays"];
	        this.fingerprint = source["fingerprint"];
	    }
	}
	export class Transfer {
	    id: number;
	    deviceId: string;
	    direction: string;
	    fileName: string;
	    fileSize: number;
	    doneBytes: number;
	    status: string;
	    sha256?: string;
	    localPath: string;
	    tid?: string;
	    // Go type: time
	    createdAt: any;
	
	    static createFrom(source: any = {}) {
	        return new Transfer(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.deviceId = source["deviceId"];
	        this.direction = source["direction"];
	        this.fileName = source["fileName"];
	        this.fileSize = source["fileSize"];
	        this.doneBytes = source["doneBytes"];
	        this.status = source["status"];
	        this.sha256 = source["sha256"];
	        this.localPath = source["localPath"];
	        this.tid = source["tid"];
	        this.createdAt = this.convertValues(source["createdAt"], null);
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

