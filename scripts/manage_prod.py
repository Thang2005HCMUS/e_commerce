#!/usr/bin/env python3
"""Quản lý Go Microservices ở môi trường PROD (docker-compose.services.prod.yml)."""

import argparse
import os
import subprocess
import sys
from pathlib import Path

ROOT_DIR = Path(__file__).resolve().parent.parent
ENV_FILE = ROOT_DIR / ".env"
INFRA_COMPOSE = ROOT_DIR / "deployments/docker/docker-compose.infra.yml"
PROD_COMPOSE = ROOT_DIR / "deployments/docker/docker-compose.services.prod.yml"

PROD_SERVICES = [
    "api-gateway",
    "user-service",
    "product-service",
    "order-service",
    "payment-service",
    "notification-service",
    "web",
]


def service_version_env_key(service: str) -> str:
    return service.upper().replace("-", "_") + "_VERSION"


def run(cmd: list[str], extra_env: dict[str, str] | None = None, check: bool = True) -> int:
    print(f">>> {' '.join(cmd)}")
    env = os.environ.copy()
    if extra_env:
        env.update(extra_env)
    result = subprocess.run(cmd, cwd=ROOT_DIR, env=env)
    if check and result.returncode != 0:
        sys.exit(result.returncode)
    return result.returncode


def compose_base(include_infra: bool = True) -> list[str]:
    cmd = ["docker", "compose", "--env-file", str(ENV_FILE)]
    if include_infra:
        cmd += ["-f", str(INFRA_COMPOSE)]
    cmd += ["-f", str(PROD_COMPOSE)]
    return cmd


def cmd_pull(args: argparse.Namespace) -> None:
    services = args.services or PROD_SERVICES
    extra_env = {"APP_VERSION": args.version} if args.version else None
    run(compose_base(include_infra=False) + ["pull"] + services, extra_env=extra_env)


def cmd_up(args: argparse.Namespace) -> None:
    services = args.services or PROD_SERVICES
    extra_env = {"APP_VERSION": args.version} if args.version else None
    run(compose_base() + ["up", "-d"] + services, extra_env=extra_env)


def cmd_down(args: argparse.Namespace) -> None:
    if args.services:
        run(compose_base(include_infra=False) + ["rm", "-sf"] + args.services)
    else:
        run(compose_base(include_infra=False) + ["down"])


def cmd_deploy(args: argparse.Namespace) -> None:
    extra_env = None
    if args.version:
        key = service_version_env_key(args.service)
        extra_env = {key: args.version}
        print(f">>> Deploy {args.service} với {key}={args.version}")

    run(compose_base(include_infra=False) + ["pull", args.service], extra_env=extra_env)
    run(compose_base() + ["up", "-d", "--no-deps", args.service], extra_env=extra_env)


def cmd_clean(_: argparse.Namespace) -> None:
    print(">>> Dọn các image prod cũ không còn container nào sử dụng...")
    run(["docker", "image", "prune", "-f"], check=False)


def cmd_ps(_: argparse.Namespace) -> None:
    run(["docker", "ps", "--filter", "name=-prod", "--format", "table {{.Names}}\t{{.Image}}\t{{.Status}}\t{{.Ports}}"])


def cmd_logs(args: argparse.Namespace) -> None:
    cmd = ["docker", "logs"]
    if args.follow:
        cmd.append("-f")
    cmd += ["--tail", str(args.tail), f"e-commerce-{args.service}-prod"]
    run(cmd)


def main() -> None:
    parser = argparse.ArgumentParser(description="Quản lý Docker services môi trường PROD")
    sub = parser.add_subparsers(dest="command", required=True)

    p_pull = sub.add_parser("pull", help="Pull prod images theo version trong .env hoặc --version")
    p_pull.add_argument("services", nargs="*", choices=PROD_SERVICES + [[]], help="Danh sách service (mặc định: tất cả)")
    p_pull.add_argument("--version", help="Ghi đè APP_VERSION khi pull")
    p_pull.set_defaults(func=cmd_pull)

    p_up = sub.add_parser("up", help="Khởi chạy các prod services")
    p_up.add_argument("services", nargs="*", choices=PROD_SERVICES + [[]], help="Danh sách service (mặc định: tất cả)")
    p_up.add_argument("--version", help="Ghi đè APP_VERSION")
    p_up.set_defaults(func=cmd_up)

    p_down = sub.add_parser("down", help="Dừng các prod services")
    p_down.add_argument("services", nargs="*", help="Danh sách service (bỏ trống để tắt hết)")
    p_down.set_defaults(func=cmd_down)

    p_deploy = sub.add_parser("deploy", help="Pull và cập nhật 1 service theo version mới")
    p_deploy.add_argument("service", choices=PROD_SERVICES, help="Tên service cần deploy")
    p_deploy.add_argument("--version", help="Version tag mới (vd: v1.0.2 hoặc git sha)")
    p_deploy.set_defaults(func=cmd_deploy)

    p_clean = sub.add_parser("clean", help="Dọn các image cũ không còn sử dụng")
    p_clean.set_defaults(func=cmd_clean)

    p_ps = sub.add_parser("ps", help="Xem danh sách container -prod đang chạy")
    p_ps.set_defaults(func=cmd_ps)

    p_logs = sub.add_parser("logs", help="Xem log của một service -prod")
    p_logs.add_argument("service", choices=PROD_SERVICES, help="Tên service")
    p_logs.add_argument("-f", "--follow", action="store_true", help="Theo dõi log real-time")
    p_logs.add_argument("--tail", type=int, default=100, help="Số dòng log cuối (mặc định: 100)")
    p_logs.set_defaults(func=cmd_logs)

    args = parser.parse_args()
    args.func(args)


if __name__ == "__main__":
    main()
