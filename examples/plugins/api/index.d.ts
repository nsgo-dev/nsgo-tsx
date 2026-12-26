// The extension API of the Plugins app, version 1.0: what an extension's default export gets, and each component it exports as its host prop. It is a type alone, so an extension's package holds nothing of the app. A release that adds to it raises the minor version, and one that breaks it the major.
export interface Host {
  readonly apiVersion: string;
  readonly app: { readonly name: string };
  readonly commands: {
    /** Adds a button to the app, which shows what run answers. */
    add(command: { title: string; run(): string | Promise<string> }): Promise<void>;
  };
}
