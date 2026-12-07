export interface Cluster {
  name: string;
  kubeConfig: string;
  alias?: string;
  status?: string;
  icon?: string;
  description?: string;
  createTime?: string;
  dashboardURL?: string;
  labels?: {};
  providerInfo?: {
    provider: string;
    clusterID: string;
    clusterName?: string;
    regionID?: string;
    vpcID?: string;
    zoneID?: string;
  };
}

export interface CreateCluster {
  name: string;
  alias?: string;
  icon?: string;
  description?: string;
  dashboardURL?: string;
  kubeConfig: string;
  labels?: {};
}

/** A cluster as its hub details it, with what its nodes hold and use. */
export interface ClusterDetail {
  name: string;
  alias?: string;
  description?: string;
  icon?: string;
  labels?: Record<string, string>;
  status?: string;
  reason?: string;
  apiServerURL?: string;
  dashboardURL?: string;
  createTime?: string;
  provider?: {
    provider?: string;
    clusterID?: string;
    clusterName?: string;
    zone?: string;
    regionID?: string;
    vpcID?: string;
  };
  resourceInfo?: {
    workerNumber: number;
    masterNumber: number;
    memoryCapacity: number;
    cpuCapacity: number;
    gpuCapacity?: number;
    podCapacity: number;
    memoryUsed: number;
    cpuUsed: number;
    gpuUsed?: number;
    podUsed: number;
    storageClassList?: string[];
  };
}
