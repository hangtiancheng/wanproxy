import { serverLabel } from "@/lib/api";
import {
  Navigate,
  NavLink,
  Route,
  Routes,
  useLocation,
} from "react-router-dom";
import {
  Activity,
  ArrowLeftRight,
  ChevronRight,
  FlaskConical,
  Gauge,
  LayoutDashboard,
  Microscope,
  Server,
  Waypoints,
  Zap,
} from "lucide-react";
import { ThemeToggle } from "@/components/theme-toggle";
import { Separator } from "@/components/ui/separator";
import {
  Sidebar,
  SidebarContent,
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarInset,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarProvider,
  SidebarRail,
  SidebarTrigger,
} from "@/components/ui/sidebar";
import { Dashboard } from "@/pages/dashboard";
import { lazy, Suspense } from "react";
import { Files } from "@/pages/files";
import { Scenarios } from "@/pages/scenarios";
import { Inspector } from "@/pages/inspector";

const Experiment = lazy(async () => ({
  default: (await import("@/pages/experiment")).Experiment,
}));
const nav = [
  { to: "/", label: "Overview", icon: LayoutDashboard },
  { to: "/experiment", label: "A/B Experiment", icon: FlaskConical },
  { to: "/files", label: "File Transfers", icon: ArrowLeftRight },
  { to: "/scenarios", label: "Protocol Benchmarks", icon: Gauge },
  { to: "/inspector", label: "Stream Inspector", icon: Microscope },
];

const backend = [
  { icon: Server, label: "Server", value: serverLabel },
  { icon: Waypoints, label: "Proxy", value: "wanproxy daemon" },
  {
    icon: Activity,
    label: "Monitor",
    value: `:${import.meta.env.VITE_MONITOR_PORT}/status`,
  },
];

export default function App() {
  const location = useLocation();
  const current = nav.find((item) =>
    item.to === "/"
      ? location.pathname === "/"
      : location.pathname.startsWith(item.to),
  );

  return (
    <SidebarProvider>
      <Sidebar collapsible="icon">
        <SidebarHeader>
          <SidebarMenu>
            <SidebarMenuItem>
              <SidebarMenuButton size="lg" render={<NavLink to="/" />}>
                <div className="flex aspect-square size-8 items-center justify-center rounded-lg bg-primary text-primary-foreground">
                  <Zap />
                </div>
                <div className="grid flex-1 text-left text-sm leading-tight">
                  <span className="truncate font-semibold">WANProxy</span>
                  <span className="truncate text-xs text-muted-foreground">
                    WAN optimization demo
                  </span>
                </div>
              </SidebarMenuButton>
            </SidebarMenuItem>
          </SidebarMenu>
        </SidebarHeader>
        <SidebarContent>
          <SidebarGroup>
            <SidebarGroupLabel>Monitor</SidebarGroupLabel>
            <SidebarGroupContent>
              <SidebarMenu>
                {nav.map((item) => (
                  <SidebarMenuItem key={item.to}>
                    <SidebarMenuButton
                      tooltip={item.label}
                      isActive={item.to === current?.to}
                      render={<NavLink to={item.to} end={item.to === "/"} />}
                    >
                      <item.icon />
                      <span>{item.label}</span>
                    </SidebarMenuButton>
                  </SidebarMenuItem>
                ))}
              </SidebarMenu>
            </SidebarGroupContent>
          </SidebarGroup>
          <SidebarGroup className="mt-auto">
            <SidebarGroupContent>
              <div className="flex flex-col gap-2 rounded-lg bg-muted/60 p-3 text-xs">
                {backend.map((row) => (
                  <div key={row.label} className="flex items-center gap-2">
                    <row.icon className="size-3.5 shrink-0 text-muted-foreground" />
                    <span className="text-muted-foreground">{row.label}</span>
                    <span className="ml-auto truncate font-mono text-[11px] text-foreground/80">
                      {row.value}
                    </span>
                  </div>
                ))}
              </div>
            </SidebarGroupContent>
          </SidebarGroup>
        </SidebarContent>
        <SidebarRail />
      </Sidebar>
      <SidebarInset className="min-w-0">
        <header className="sticky top-0 z-10 flex h-14 shrink-0 items-center gap-2 border-b bg-background/80 px-4 backdrop-blur-sm">
          <SidebarTrigger className="-ml-1" />
          <Separator orientation="vertical" className="mr-1 h-4" />
          <nav className="flex min-w-0 items-center gap-1.5 text-sm text-muted-foreground">
            <span className="hidden sm:inline">WANProxy</span>
            <ChevronRight className="hidden size-3.5 sm:block" />
            <span className="truncate font-medium text-foreground">
              {current?.label ?? "Overview"}
            </span>
          </nav>
          <div className="ml-auto flex items-center gap-2">
            <ThemeToggle />
          </div>
        </header>
        <div className="min-w-0 flex-1 p-4 lg:p-6">
          <Routes>
            <Route path="/" element={<Dashboard />} />
            <Route
              path="/experiment"
              element={
                <Suspense fallback={<p role="status">Loading experiment…</p>}>
                  <Experiment />
                </Suspense>
              }
            />
            <Route path="/files" element={<Files />} />
            <Route path="/scenarios" element={<Scenarios />} />
            <Route path="/inspector" element={<Inspector />} />
            <Route path="*" element={<Navigate replace to="/" />} />
          </Routes>
        </div>
      </SidebarInset>
    </SidebarProvider>
  );
}
