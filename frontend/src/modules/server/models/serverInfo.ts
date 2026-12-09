export interface ServerInfo {
  collectedAt: number;
  host: ServerHostInfo;
  cpu: ServerCPUInfo;
  memory: ServerMemoryInfo;
  storage: ServerStorageInfo;
  network: ServerNetworkInfo;
  process: ServerProcessInfo;
}

interface ServerHostInfo {
  hostname: string;
  os: string;
  platform?: string;
  architecture: string;
  kernel?: string;
  uptimeSec?: number;
  bootedAt?: number;
  serviceUptimeSec: number;
  appVersion: string;
  goVersion: string;
  dataPath: string;
  workspacePath: string;
}

interface ServerCPUInfo {
  logicalCores: number;
  model?: string;
  usagePercent?: number;
  loadAverage1?: number;
  loadAverage5?: number;
  loadAverage15?: number;
}

interface ServerMemoryInfo {
  totalBytes: number;
  usedBytes: number;
  availableBytes: number;
  freeBytes: number;
  cachedBytes: number;
  buffersBytes: number;
  usagePercent: number;
  swapTotalBytes: number;
  swapUsedBytes: number;
  swapFreeBytes: number;
}

interface ServerStorageInfo {
  totalBytes: number;
  usedBytes: number;
  availableBytes: number;
  usagePercent: number;
  mounts: ServerStorageMount[];
}

interface ServerStorageMount {
  device?: string;
  mountPath: string;
  filesystem?: string;
  totalBytes: number;
  usedBytes: number;
  availableBytes: number;
  usagePercent: number;
}

interface ServerNetworkInfo {
  receivedBytes: number;
  sentBytes: number;
  interfaces: ServerNetworkInterface[];
}

interface ServerNetworkInterface {
  name: string;
  mtu?: number;
  hardwareAddress?: string;
  addresses?: string[];
  receivedBytes: number;
  sentBytes: number;
  loopback: boolean;
  up: boolean;
}

interface ServerProcessInfo {
  pid: number;
  goroutines: number;
  openFileHandles?: number;
  allocatedBytes: number;
  heapInUseBytes: number;
  systemMemoryBytes: number;
}
