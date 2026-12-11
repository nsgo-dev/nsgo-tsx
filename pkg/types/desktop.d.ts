// The nsgo/desktop module: what macOS, Windows, Linux and browsers in the
// desktop idiom have. Elsewhere its calls do nothing.

import type { Accessor, Permission, PermissionStatus } from "./index";
import type { Bounds, ImageSource, Point, Size } from "./types";

export declare const isAvailable: boolean;
/** Whether Window.setLevel stacks the window: true on macOS, Windows and Linux on X11; false on Wayland, embedded views, non-desktop platforms and scopes without a window. */
export declare const canSetWindowLevel: Accessor<boolean>;
/** Whether Window.setFrame moves the window to the position it gives: true on macOS, Windows and X11; false on Wayland, embedded views and scopes without a window. */
export declare const canPlaceWindows: Accessor<boolean>;
/** A window's title bar area: the height of the system's title bar, and the insets its window controls keep of the window's edges. */
export interface TitleBarArea { height: number; left: number; right: number }
/** The title bar area of the app's window, in which the app's own bar leaves room for the window controls. A view in another window reads the app's window too. */
export declare const titleBar: Accessor<TitleBarArea>;
export type MenuRole = "about" | "hide" | "hideOthers" | "showAll" | "quit" | "undo" | "redo" | "cut" | "copy" | "paste" | "selectAll" | "minimize" | "zoom" | "toggleFullScreen" | "close" | "pasteAndMatchStyle" | "delete" | "startSpeaking" | "stopSpeaking" | "bringAllToFront" | "services" | "windowMenu" | "helpMenu";
/** An icon shown beside a native menu item: an ImageSource, an inline SVG document, or an icon descriptor. */
export type MenuIcon = ImageSource | { source?: ImageSource; svg?: string; template?: boolean };
export type MenuItem =
  | { type: "separator" }
  | { label?: string; icon?: MenuIcon; role?: MenuRole; shortcut?: string;
      /** Whether the shortcut chooses it while a text field has the keyboard focus: "always" (default), "auto" (unless the field uses the key) or "notEditing". */
      when?: "always" | "auto" | "notEditing"; disabled?: boolean; checked?: boolean; radio?: boolean; onSelect?: () => void; submenu?: readonly (MenuItem | null | undefined | false)[] };
export interface MenuModule {
  setApplicationMenu(items: readonly (MenuItem | null | undefined | false)[] | null): void;
  popup(items: readonly (MenuItem | null | undefined | false)[], at?: Point): Promise<void>;
}
export declare const Menu: MenuModule;
/** Whether the window's menu bar shows (Windows, Linux). */
export type MenuBarMode = "shown" | "autoHide";
/** How the window's title bar looks. */
export type TitleBarStyle = "default" | "hidden" | "system";
/** A window's frame: the part of it to move, in points; a field left out keeps its value. */
export interface WindowFrame { origin?: Partial<Point>; size?: Partial<Size>; animated?: boolean }
/** What limits the window: its content's sizes in points, and what the user may do to it. A field left out limits nothing. */
export interface WindowConstraints { minWidth?: number; minHeight?: number; maxWidth?: number; maxHeight?: number; resizable?: boolean; minimizable?: boolean; maximizable?: boolean }
/** Where the window sits among the others. */
export type WindowLevel = "normal" | "floating" | "desktopIcon";
/** The workspaces the window shows on: the one it opened on, or every one (macOS's Spaces and other apps' full screen spaces, virtual desktops on X11). */
export type WindowWorkspaces = "current" | "all";
export interface WindowModule {
  setTitle(title: string): void;
  setTitleBar(style: TitleBarStyle, height?: number | null): void;
  setMenuBar(mode: MenuBarMode): void;
  minimize(): void;
  toggleMaximize(): void;
  toggleFullScreen(): void;
  setFrame(frame: WindowFrame): void;
  setConstraints(constraints: WindowConstraints): void;
  setLevel(level: WindowLevel): void;
  setWorkspaces(workspaces: WindowWorkspaces): void;
  orderFront(): void;
  close(): void;
}
export declare const Window: WindowModule;
/** The app's window, which `Window` acts on: the same object. A view in another window gets the app's window too. */
export declare function currentWindow(): WindowModule;
/** A display the platform reports, in screen coordinates, in points. */
export interface Display {
  id: string;
  bounds: Bounds;
  /** The part of it windows use. */
  visibleBounds: Bounds;
  scale: number;
  /** Whether it is the main display. */
  main: boolean;
  /** The active mode's rate in Hz, or 0 where the platform does not report it. */
  refreshRate: number;
}
/** The app's displays, tracked: plugging in a display or arranging them again changes them. Empty off desktops. */
export declare const displays: Accessor<readonly Display[]>;
/** The tray icon and what a click on it does. A field left out clears it. */
export interface TrayOptions {
  icon?: MenuIcon | null;
  /** Text beside the icon, on macOS. */
  title?: string;
  /** What shows as the pointer rests on the icon. */
  tooltip?: string;
  /** The menu its secondary click shows, and its primary click without `onClick`. */
  menu?: readonly (MenuItem | null | undefined | false)[];
  onClick?: () => void;
}
export interface TrayModule {
  /** Adds the app's tray icon, follows its options when it shows already, and takes it away with `null`. */
  set(options: TrayOptions | null): void;
}
/** The app's tray icon: one per app, and app-wide. Sandboxes need `nsgo/desktop.Tray` named to have it. */
export declare const Tray: TrayModule;
/** The app's own events, and its end. */
export type ApplicationEvent = "reopen";
export interface ApplicationModule {
  /** Adds a listener of an app event, which runs while the component that added it lives, and returns the function that stops it. */
  on(event: ApplicationEvent, listener: () => void): () => void;
  /** Ends the app, after the quit handlers it registered. App-wide; sandboxes need `nsgo/desktop.Application.quit` named to have it. */
  quit(): void;
}
/** The events of the app's own life: `reopen` runs when the user opens the app again while it runs. App-wide; sandboxes need `nsgo/desktop.Application` named to have it. */
export declare const Application: ApplicationModule;
/** Options for `guide`: which app the guide holds out for the user to drag into System Settings. Sandboxed code must leave `app` empty. */
export interface GuideOptions {
  app?: string;
  name?: string;
}
/** An active permission guide started by `guide`. */
export interface PermissionGuide {
  /** Resolves with the permission's status once granted, closed, or stopped. */
  readonly result: Promise<PermissionStatus>;
  /** Ends the guide early. */
  stop(): void;
}
/** Opens the system settings page for `permission` and guides the user to grant it on desktops; elsewhere `result` resolves with the current status at once. */
export declare function guide(permission: Permission, options?: GuideOptions | null): PermissionGuide;
