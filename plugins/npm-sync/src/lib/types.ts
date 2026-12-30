export type State =
  | "pending"
  | "exists"
  | "differs"
  | "duplicate"
  | "invalid"
  | "not-published"
  | "ambiguous-port"
  | "no-port"
  | "no-ip"
  | "disabled"
  | "secondary"
  | "external";

export type Override = {
  host?: string;
  aliases?: string[];
  scheme?: string;
  port?: number;
  disabled?: boolean;
};

export type PortOption = { containerPort: number; publishedPort?: number };

export type ContainerRow = {
  container: string;
  project?: string;
  image: string;
  domain: string;
  aliases?: string[];
  override?: Override;
  state: State;
  detail: string;
  scheme: string;
  containerIp?: string;
  network?: string;
  containerPort?: number;
  publishedPort?: number;
  portOptions?: PortOption[];
  npmDomains?: string[];
  targetHost?: string;
  targetPort?: number;
  npmHostId?: number;
  npmTarget?: string;
};

export type Settings = {
  url: string;
  identity: string;
  zone: string;
  mode: string;
  hostAddress: string;
  network: string;
  scheme: string;
  hasSecret: boolean;
};

export type Sync = {
  synced: string;
  url: string;
  zone: string;
  mode: string;
  hostAddress?: string;
  problem: string;
  npmHosts: number;
  containers: ContainerRow[];
};

export type Environment = { id: string; name: string };

export type DomainCheck = {
  input: string;
  domain?: string;
  available: boolean;
  reason: string;
  npmHostId?: number;
  npmTarget?: string;
  container?: string;
};

export type Reply<T> = {
  byEnvironment: { environment: Environment; data: T }[];
  failedEnvironments: { environment: Environment; message: string }[];
};

export type Status = { settings?: Settings; sync?: Sync };

export type Editing = { environmentId: string; environmentName: string; container: string };

export type EditForm = {
  host: string;
  aliases: string;
  scheme: string;
  port: string;
  customPort: string;
  disabled: boolean;
};

export type Form = {
  url: string;
  identity: string;
  secret: string;
  zone: string;
  mode: string;
  hostAddress: string;
  network: string;
  scheme: string;
  networks: string[];
};

export type ApplyResult = { action?: string; hostId?: number };

export type CommandMethod =
  | "status"
  | "sync"
  | "networks"
  | "save"
  | "secret"
  | "override"
  | "apply"
  | "delete"
  | "check";
