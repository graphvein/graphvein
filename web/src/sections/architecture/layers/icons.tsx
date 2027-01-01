// The icons of the layered map: one per role and one per marker. A marker
// that another list has too uses that list's icon (lib/markers.ts); the Help
// page draws its table of the map from here.

import {
  AppWindow,
  ArrowUpRight,
  Box as BoxIcon,
  CircleQuestionMark,
  CloudCog,
  Cog,
  Container,
  Database,
  Folder,
  FolderGit2,
  Globe,
  Inbox,
  Lock,
  Monitor,
  Package,
  Plug,
  Puzzle,
  Server,
  Smartphone,
  SquareArrowOutUpRight,
  SquarePlay,
  Terminal,
  TestTube,
  Unlink,
  Waypoints,
  Wrench,
  type LucideIcon,
} from "lucide-react";

import type { MarkKind } from "@/sections/architecture/layers/parts";

export const ROLE_ICON: Record<string, LucideIcon> = {
  web_app: AppWindow,
  desktop_app: Monitor,
  mobile_app: Smartphone,
  website: Globe,
  server: Server,
  worker: Cog,
  service: BoxIcon,
  gateway: Waypoints,
  cli: Terminal,
  infrastructure: CloudCog,
  native_module: Puzzle,
  package: Package,
  tooling: Wrench,
  tests: TestTube,
  example: SquarePlay,
  database: Database,
  queue: Inbox,
  external_system: SquareArrowOutUpRight,
  repository: FolderGit2,
  folder: Folder,
  unknown: CircleQuestionMark,
};

/** MARK is a marker's icon and its words in the legend. */
export const MARK: Record<MarkKind, { Icon: LucideIcon; words: string; turned?: boolean }> = {
  unlinked: { Icon: Unlink, words: "Calls not linked" },
  unmatched: { Icon: CircleQuestionMark, words: "Queries without a table" },
  across: { Icon: FolderGit2, words: "Calls linked to another repository" },
  unread: { Icon: CircleQuestionMark, words: "Manifest not read" },
  gateway: { Icon: Waypoints, words: "Gateway" },
  deploy: { Icon: Container, words: "Dockerfile or Compose service" },
  tls: { Icon: Lock, words: "TLS set in a deployment file" },
  packages: { Icon: Package, words: "Packages used" },
  sdk: { Icon: Plug, words: "SDK imports" },
  tests: { Icon: TestTube, words: "Test files" },
  out: { Icon: ArrowUpRight, words: "Calls out" },
  in: { Icon: ArrowUpRight, words: "Calls in", turned: true },
  subfolders: { Icon: Folder, words: "Subfolders" },
};

export function RoleIcon({ role, className }: { role: string; className?: string }) {
  const Icon = ROLE_ICON[role] ?? CircleQuestionMark;
  return <Icon aria-hidden="true" className={className ?? "gvl-ic"} />;
}
