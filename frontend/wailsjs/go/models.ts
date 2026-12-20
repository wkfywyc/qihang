export namespace model {
	
	export class AppInfo {
	    id: string;
	    name: string;
	    path: string;
	    target?: string;
	    args?: string;
	    workDir?: string;
	    iconData?: string;
	    iconHint?: string;
	    source: string;
	    addedAt: number;
	    isManual: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AppInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.path = source["path"];
	        this.target = source["target"];
	        this.args = source["args"];
	        this.workDir = source["workDir"];
	        this.iconData = source["iconData"];
	        this.iconHint = source["iconHint"];
	        this.source = source["source"];
	        this.addedAt = source["addedAt"];
	        this.isManual = source["isManual"];
	    }
	}
	export class MaterialSpec {
	    key: string;
	    nameKey: string;
	    theme: string;
	    blur: number;
	    sat: number;
	    alpha: number;
	    tint: number[];
	    grain: number;
	    hair: number;
	    hair2: number;
	    shadow: number;
	    tile: number;
	    tileEdge: number;
	    topBar: number;
	    frosted: boolean;
	
	    static createFrom(source: any = {}) {
	        return new MaterialSpec(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.nameKey = source["nameKey"];
	        this.theme = source["theme"];
	        this.blur = source["blur"];
	        this.sat = source["sat"];
	        this.alpha = source["alpha"];
	        this.tint = source["tint"];
	        this.grain = source["grain"];
	        this.hair = source["hair"];
	        this.hair2 = source["hair2"];
	        this.shadow = source["shadow"];
	        this.tile = source["tile"];
	        this.tileEdge = source["tileEdge"];
	        this.topBar = source["topBar"];
	        this.frosted = source["frosted"];
	    }
	}
	export class AppearanceState {
	    materials: MaterialSpec[];
	    selected: string;
	    alpha: number;
	    alphaOverride: number;
	    effective: string;
	    scope: string;
	    follows: boolean;
	    composited: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AppearanceState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.materials = this.convertValues(source["materials"], MaterialSpec);
	        this.selected = source["selected"];
	        this.alpha = source["alpha"];
	        this.alphaOverride = source["alphaOverride"];
	        this.effective = source["effective"];
	        this.scope = source["scope"];
	        this.follows = source["follows"];
	        this.composited = source["composited"];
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
	export class Platform {
	    id: string;
	    nameKey: string;
	    url: string;
	    color: string;
	    category: string;
	    name?: string;
	    iconData?: string;
	    statusKey?: string;
	
	    static createFrom(source: any = {}) {
	        return new Platform(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.nameKey = source["nameKey"];
	        this.url = source["url"];
	        this.color = source["color"];
	        this.category = source["category"];
	        this.name = source["name"];
	        this.iconData = source["iconData"];
	        this.statusKey = source["statusKey"];
	    }
	}
	export class Bootstrap {
	    lang: string;
	    langPreference: string;
	    theme: string;
	    material: string;
	    glassAlpha: number;
	    autoStart: boolean;
	    ruleCount: number;
	    strings: Record<string, string>;
	    apps: AppInfo[];
	    platforms: Platform[];
	    categories: string[];
	    appDataDir: string;
	    extraKeywords: string[];
	    sources: Record<string, number>;
	    scanned: number;
	    lastScanAt: number;
	    lastScanMs: number;
	    version: string;
	    goVersion: string;
	    wailsVersion: string;
	
	    static createFrom(source: any = {}) {
	        return new Bootstrap(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.lang = source["lang"];
	        this.langPreference = source["langPreference"];
	        this.theme = source["theme"];
	        this.material = source["material"];
	        this.glassAlpha = source["glassAlpha"];
	        this.autoStart = source["autoStart"];
	        this.ruleCount = source["ruleCount"];
	        this.strings = source["strings"];
	        this.apps = this.convertValues(source["apps"], AppInfo);
	        this.platforms = this.convertValues(source["platforms"], Platform);
	        this.categories = source["categories"];
	        this.appDataDir = source["appDataDir"];
	        this.extraKeywords = source["extraKeywords"];
	        this.sources = source["sources"];
	        this.scanned = source["scanned"];
	        this.lastScanAt = source["lastScanAt"];
	        this.lastScanMs = source["lastScanMs"];
	        this.version = source["version"];
	        this.goVersion = source["goVersion"];
	        this.wailsVersion = source["wailsVersion"];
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
	export class Diagnostics {
	    appVersion: string;
	    goVersion: string;
	    wailsVersion: string;
	    platform: string;
	    lang: string;
	    theme: string;
	    material: string;
	    glassAlpha: number;
	    floatMaterial: string;
	    floatGlassAlpha: number;
	    autoStart: boolean;
	    appDataDir: string;
	    webViewDataDir: string;
	    appCount: number;
	    platformCount: number;
	    openWindows: number;
	    hiddenCount: number;
	    sources: Record<string, number>;
	    lastScanAt: number;
	
	    static createFrom(source: any = {}) {
	        return new Diagnostics(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.appVersion = source["appVersion"];
	        this.goVersion = source["goVersion"];
	        this.wailsVersion = source["wailsVersion"];
	        this.platform = source["platform"];
	        this.lang = source["lang"];
	        this.theme = source["theme"];
	        this.material = source["material"];
	        this.glassAlpha = source["glassAlpha"];
	        this.floatMaterial = source["floatMaterial"];
	        this.floatGlassAlpha = source["floatGlassAlpha"];
	        this.autoStart = source["autoStart"];
	        this.appDataDir = source["appDataDir"];
	        this.webViewDataDir = source["webViewDataDir"];
	        this.appCount = source["appCount"];
	        this.platformCount = source["platformCount"];
	        this.openWindows = source["openWindows"];
	        this.hiddenCount = source["hiddenCount"];
	        this.sources = source["sources"];
	        this.lastScanAt = source["lastScanAt"];
	    }
	}
	export class FloatPosition {
	    x: number;
	    y: number;
	
	    static createFrom(source: any = {}) {
	        return new FloatPosition(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.x = source["x"];
	        this.y = source["y"];
	    }
	}
	export class MatchInfo {
	    id: string;
	    name: string;
	    keyword: string;
	    fieldKey: string;
	    manual: boolean;
	
	    static createFrom(source: any = {}) {
	        return new MatchInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.keyword = source["keyword"];
	        this.fieldKey = source["fieldKey"];
	        this.manual = source["manual"];
	    }
	}
	
	
	export class WindowInfo {
	    id: string;
	    name: string;
	    url: string;
	
	    static createFrom(source: any = {}) {
	        return new WindowInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.url = source["url"];
	    }
	}

}

