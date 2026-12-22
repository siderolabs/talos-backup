# talos-backup

talos-backup is a dead simple backup tool for Talos Linux-based Kubernetes clusters.
The goal is simple: run this as a cronjob in a desire cluster, take an etcd snapshot, push said snapshot to s3 or Azure Blob Storage.

## Installation

talos-backup runs directly in Kubernetes on a given Talos cluster.

To enable the necessary Talos API access for a pod you will need the following modifications in your machine config:

```yaml
spec:
  machine:
    features:
      kubernetesTalosAPIAccess:
        enabled: true
        allowedRoles:
        - os:etcd:backup
        allowedKubernetesNamespaces:
        - default
```

You will need a public/private key pair to encrypt(public key) and decrypt(private key) your backups.
This service uses `age` for encryption.
Find [installation instructions here](https://github.com/FiloSottile/age#installation).
Run `age-keygen` and backup the keys in a place where you won't lose them.

The file `cronjob.sample.yaml` specifies a kubernetes CronJob that backs up a cluster every 10 minutes.
Customize it and substitute the age public key.
S3 configurations may be supplied in whatever way the Go AWS SDK v2 expects them, in this example we happen to use environment variables.

Apply the CronJob:

```bash
kubectl apply -f cronjob.sample.yaml
```

To test what you deployed you can trigger the job manually:

```bash
kubectl create job --from=cronjob/talos-backup my-test-job
```

## Configuration

### Compression

About compression, it is disabled by default.
You can turn it on by setting ENABLE_COMPRESSION to "true" in the environement variable list in `cronjob.sample.yaml`.
Talos backup will compress the etcd snapshot with zstd algorithm before encrypt it.

### Use Path Style

When `CUSTOM_S3_ENDPOINT` is set, talos-backup uses path-style addressing (`https://endpoint/bucket/key`) by default, which works with most S3-compatible providers.
Set `USE_PATH_STYLE` to `"false"` for providers that require virtual-hosted-style addressing (`https://bucket.endpoint/key`).
`USE_PATH_STYLE` is ignored for AWS S3 (no `CUSTOM_S3_ENDPOINT`).

### Azure Blob Storage

Set `STORAGE_BACKEND` to `"azure"` to upload to Azure Blob Storage instead of S3 (the default is `"s3"`).

| Variable | Description |
|---|---|
| `AZURE_STORAGE_ACCOUNT` | Storage account name. The service URL is `https://<account>.blob.core.windows.net/`. |
| `AZURE_STORAGE_ENDPOINT` | Optional service URL, for other Azure clouds or Azurite (`http://127.0.0.1:10000/devstoreaccount1`). |
| `AZURE_STORAGE_KEY` | Optional storage account key. |
| `AZURE_STORAGE_SAS` | Optional shared access signature, for example scoped to the container. It needs the create and write permissions. |
| `BUCKET` | Name of the blob container. It must exist. |
| `S3_PREFIX` | Optional blob name prefix, same as with S3. |

Without `AZURE_STORAGE_KEY` or `AZURE_STORAGE_SAS`, talos-backup uses the default Azure credential chain:
a service principal (`AZURE_CLIENT_ID`, `AZURE_CLIENT_SECRET`, `AZURE_TENANT_ID`), workload identity or managed identity.
The identity needs the `Storage Blob Data Contributor` role on the container or the storage account.

The snapshot is uploaded as a block blob named `<prefix>/<cluster>-<timestamp>.snap[.zst][.age]`, like the S3 object key.

### Retention

The easiest way to set retention is to set the lifecycle policy on the storage bucket itself.
On Azure, use a lifecycle management rule of the storage account, filtered on the container.

#### S3 backend specific notes

* Backblaze:
  * In the list of buckets, click on "Lifecycle Settings" next to your bucket that stores the Talos backups.
  * Select "Use custom lifecycle rules".
  * Leave the "File Path" box empty.
  * In the "Days Till Hide", put the number of days - 1 of your desired retention, then 1 on "Days Till Delete".
  * Click on "Update Bucket"

## Development

You may build the binary with:

```bash
make talos-backup
```

or as a container image with:

```bash
make REGISTRY=registry.example.com USERNAME=myusername PUSH=true TAG=latest image-talos-backup
```
