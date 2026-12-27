import { getKubernetesInfo } from './k8s-api.js';
import { metric } from './metric.js';

const group = document.getElementById('k8s');
const cpu = metric(group, 'cpu', 'CPU');
const pod = metric(group, 'pod', 'POD');
const mem = metric(group, 'mem', 'MEM');

async function refreshK8sInfo() {
  const { cpuUsed, cpuAvailable, memoryUsed, memoryAvailable, podsInfo } = await getKubernetesInfo();
  const { numReady, numItems } = podsInfo;
  cpu(`${cpuUsed} / ${cpuAvailable} Units`, cpuUsed / cpuAvailable);
  pod(`${numReady} / ${numItems} Requested`, numReady / numItems);
  mem(`${memoryUsed} / ${memoryAvailable} GB`, memoryUsed / memoryAvailable);
}

refreshK8sInfo();
setInterval(refreshK8sInfo, 10000);
