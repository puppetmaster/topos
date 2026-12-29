// Déclarations pour le contrôle de types du JavaScript (npm run types, jsconfig.json).
// Le code reste du JavaScript : ce fichier ne décrit que ce que TypeScript ne peut pas déduire seul.

// Fonctions pures partagées entre l'éditeur (script global) et les tests Node (module.exports) :
// TypeScript voit ces fichiers comme des modules CommonJS, le navigateur comme des scripts.
declare const Renum: any;
declare const Orient: any;
declare const ChoiceZoom: any;
declare const GeoMath: any;
declare const MdSer: any;
// geomap.js exporte GeoMath pour node : TypeScript y voit un module, ses fonctions de fenêtre sont déclarées ici.
declare function pickOnMap(o: any): Promise<{ lat: number, lon: number } | null>;
declare function drawTrailOnMap(o: any): Promise<[number, number][] | null>;
declare function mapButton(o: any): HTMLButtonElement;
declare const RefMath: any;
declare const PointMath: any;

// Le DOM typé ne sait pas qu'un événement vise un élément : ces scripts le vérifient avant usage
// (closest, matches…) ou ne s'abonnent qu'à des éléments.
interface EventTarget {
  closest(selectors: string): any;
  matches(selectors: string): boolean;
  click(): void;
  blur(): void;
  readonly type?: string;
}
interface Element {
  hidden: boolean;
  focus(options?: FocusOptions): void;
}
interface ChildNode {
  setAttribute(name: string, value: string): void;
}

// Points d'accès de débogage et des tests Chromium.
interface Window {
  __topoEditor: any;
  __topoTheme: any;
  croquisFlush: () => Promise<boolean>;
}

// API Network Information (Chromium) : lue si présente pour économiser les données.
interface Navigator {
  readonly connection?: { saveData?: boolean; effectiveType?: string };
}
