# aws-rds-maintenance-machine

A web app that runs multi-step Amazon Aurora cluster maintenance, such as
instance class changes and engine upgrades, as step-by-step operations you can
watch, pause and resume.

![RDS Maintenance Machine screenshot](docs/assets/screenshot-00.png)

## Features

- Change instance classes with brief failovers instead of an outage
- Upgrade Aurora PostgreSQL or MySQL engines through Blue/Green deployments
- Apply pending parameter changes with rolling reboots
- Carries RDS Proxy targets and custom parameter groups across upgrades
- Shows every step's progress in a web UI
- Pauses on errors and before risky upgrade steps for you to decide
- Saves operations to disk and picks them up after a restart
- Optional Slack notifications

## How it works

The app is one Go binary that serves a React UI and a JSON API. Each
operation is a list of steps built from the cluster's current state. A
background worker runs the steps in order, polls AWS while it waits for a
change, and saves the operation after each step. A step that keeps failing
pauses the operation. See [architecture](docs/architecture.md) for states
and storage.

| Operation            | `type`                 | Steps                                                                                                                       |
| -------------------- | ---------------------- | --------------------------------------------------------------------------------------------------------------------------- |
| Instance type change | `instance_type_change` | Add a temporary instance of the new class, fail over to it, modify each instance, fail back, delete the temporary instance. |
| Storage type change  | `storage_type_change`  | The same pattern, changing each instance's storage type.                                                                    |
| Instance cycle       | `instance_cycle`       | The same pattern, rebooting each instance to apply pending parameter changes.                                               |
| Engine upgrade       | `engine_upgrade`       | Copy custom parameter groups to the new version, create a Blue/Green deployment, switch over, delete the old cluster.       |

- Autoscaled readers are left alone. `exclude_instances` skips more, and
  `skip_temp_instance` skips the temporary instance and its failovers.
- RDS Proxies keep their targets through an engine upgrade and follow the
  switchover. Aurora global databases are the exception: Blue/Green doesn't
  support RDS Proxy there, so the upgrade deregisters the cluster from its
  proxies first and registers it again after the switchover. Connections
  through the proxy fail in between.
- By default an engine upgrade pauses before the switchover, before cleanup
  and, for a global database, before deregistering proxy targets. Cleanup
  snapshots the old cluster as `<cluster>-old1-final-<operation id prefix>`,
  then deletes it.
- Rollback deletes the temporary instance. It doesn't undo instances that
  were already modified.

## Quick start

Try it without AWS: `make demo` runs the app against a mock RDS API at
<http://localhost:8080>, with sample clusters.

To work on real clusters, with Docker and your `~/.aws` profiles:

```sh
cp .env.example .env   # set AWS_PROFILE and AWS_REGION
make server            # http://localhost:3010
make server-logs
make server-stop
```

Or build and run the binary, which needs Go and Node.js:

```sh
make build-server
AWS_PROFILE=your-profile AWS_REGION=us-east-1 ./var/dist/server   # http://localhost:3000
```

Set `APP_ADMIN_TOKEN` to require a bearer token on every API request; the UI
asks for it once per browser tab. Without it the API has no authentication and
anyone who can reach the server can change your clusters, so run it on your own
machine.

## Configuration

Environment variables. The server also reads `.env` from its working
directory.

| Variable                    | Description                                                     | Default     |
| --------------------------- | --------------------------------------------------------------- | ----------- |
| `APP_PORT`                  | HTTP port.                                                      | `3000`      |
| `APP_BASE_PATH`             | URL path prefix, such as `/rds-maint`.                          | unset       |
| `AWS_REGION`                | Default AWS region.                                             | `us-east-1` |
| `AWS_PROFILE`               | AWS credentials profile.                                        | unset       |
| `APP_DATA_DIR`              | Directory operations are saved in.                              | `./data`    |
| `APP_AUTO_RESUME`           | Resume running operations after a restart; `false` pauses them. | `true`      |
| `APP_DEFAULT_WAIT_TIMEOUT`  | Seconds a step waits for AWS before it fails.                   | `2700`      |
| `APP_DEFAULT_POLL_INTERVAL` | Seconds between AWS status checks.                              | `30`        |
| `APP_SLACK_TOKEN`           | Slack bot token. Setting it turns on notifications.             | unset       |
| `APP_SLACK_CHANNEL`         | Slack channel for notifications.                                | unset       |
| `APP_ADMIN_TOKEN`           | Bearer token for every API request. Unset leaves the API open.  | unset       |
| `APP_TLS_ENABLED`           | Serve HTTPS with `APP_TLS_CERT_PATH` and `APP_TLS_KEY_PATH`.    | `false`     |
| `APP_DEBUG_ENABLED`         | Debug logging.                                                  | `false`     |

## IAM permissions

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Effect": "Allow",
      "Action": [
        "rds:DescribeDBClusters",
        "rds:ModifyDBCluster",
        "rds:FailoverDBCluster",
        "rds:DeleteDBCluster",
        "rds:DescribeDBInstances",
        "rds:CreateDBInstance",
        "rds:ModifyDBInstance",
        "rds:DeleteDBInstance",
        "rds:RebootDBInstance",
        "rds:CreateDBClusterSnapshot",
        "rds:DescribeDBClusterSnapshots",
        "rds:DescribeDBClusterParameterGroups",
        "rds:DescribeDBClusterParameters",
        "rds:CreateDBClusterParameterGroup",
        "rds:ModifyDBClusterParameterGroup",
        "rds:DescribeDBParameterGroups",
        "rds:DescribeDBParameters",
        "rds:CreateDBParameterGroup",
        "rds:ModifyDBParameterGroup",
        "rds:CreateBlueGreenDeployment",
        "rds:DescribeBlueGreenDeployments",
        "rds:SwitchoverBlueGreenDeployment",
        "rds:DeleteBlueGreenDeployment",
        "rds:DescribeDBProxies",
        "rds:DescribeDBProxyTargetGroups",
        "rds:DescribeDBProxyTargets",
        "rds:RegisterDBProxyTargets",
        "rds:DeregisterDBProxyTargets",
        "rds:DescribeDBEngineVersions",
        "rds:DescribeOrderableDBInstanceOptions",
        "rds:DescribeEvents",
        "rds:ListTagsForResource",
        "rds:AddTagsToResource",
        "ec2:DescribeRegions"
      ],
      "Resource": "*"
    }
  ]
}
```

## HTTP API

Cluster routes take the cluster in an `x-cluster-id` header and the region in
`x-region`. With `APP_ADMIN_TOKEN` set, every route needs an
`Authorization: Bearer <token>` header.

| Method   | Path                                    | Description                                                     |
| -------- | --------------------------------------- | --------------------------------------------------------------- |
| `GET`    | `/api/config`                           | Public configuration.                                           |
| `GET`    | `/api/operations`                       | List operations.                                                |
| `POST`   | `/api/operations`                       | Create an operation.                                            |
| `GET`    | `/api/operations/:id`                   | Get an operation.                                               |
| `PATCH`  | `/api/operations/:id`                   | Set `wait_timeout` or `pause_before_steps`.                     |
| `DELETE` | `/api/operations/:id`                   | Delete an operation that hasn't started.                        |
| `POST`   | `/api/operations/:id/start`             | Start an operation.                                             |
| `POST`   | `/api/operations/:id/pause`             | Pause a running operation.                                      |
| `POST`   | `/api/operations/:id/resume`            | Resume with `continue`, `rollback`, `abort` or `mark_complete`. |
| `POST`   | `/api/operations/:id/reset`             | Reset a paused operation to a step.                             |
| `GET`    | `/api/operations/:id/events`            | Get an operation's event log.                                   |
| `GET`    | `/api/regions`                          | List AWS regions.                                               |
| `GET`    | `/api/regions/:region/clusters`         | List clusters in a region.                                      |
| `GET`    | `/api/cluster`                          | Get a cluster and its instances.                                |
| `GET`    | `/api/cluster/upgrade-targets`          | List valid engine upgrade versions.                             |
| `GET`    | `/api/cluster/instance-types`           | List available instance classes.                                |
| `GET`    | `/api/cluster/proxies`                  | List the cluster's RDS Proxies.                                 |
| `GET`    | `/api/cluster/blue-green`               | List the cluster's Blue/Green deployments.                      |
| `GET`    | `/api/cluster/blue-green-prerequisites` | Check the cluster is ready for a Blue/Green deployment.         |
| `GET`    | `/api/cluster/events`                   | List recent RDS events for the cluster.                         |

Create an operation:

```sh
curl -X POST localhost:3000/api/operations \
  -H "Authorization: Bearer $APP_ADMIN_TOKEN" -d '{
  "type": "instance_type_change",
  "cluster_id": "my-cluster",
  "region": "us-east-1",
  "params": {"target_instance_type": "db.r6g.xlarge"}
}'
```

## Development

You need Go (the version in `go.mod`) and Node.js 22 for the UI. The built UI
is committed in `internal/app/ui/dist` and embedded in the binary, so run
`make build-ui` after changing `ui/`.

```sh
make build-server         # build the UI, then the server into var/dist/server
make build-server-no-ui   # build the server with the committed UI
make test                 # all Go tests with the race detector
make test-verify          # scenarios in fixtures/scenarios.yaml against the mock RDS API
make ui-dev               # Vite dev server against the demo on port 8080
go vet ./... && gofmt -l . && (cd ui && npm run lint)   # checks CI runs
```

`make demo` (or `go run ./cmd/demo`) serves the app on port 8080 and a mock
RDS API on port 9080, seeded with the `demo-single`, `demo-multi`,
`demo-autoscaled` and `demo-upgrade` clusters. View or change the mock's
state at <http://localhost:9080/mock/state>.

Pull request titles follow
[Conventional Commits](https://www.conventionalcommits.org/). Each merge to
`main` is tagged and released.

## License

Apache-2.0. See [LICENSE](LICENSE).
