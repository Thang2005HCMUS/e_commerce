#!/usr/bin/env python3
"""Quản lý Go Microservices ở môi trường LOCAL (docker-compose.services.local.yml)."""

import argparse
import subprocess
import sys
from pathlib import Path

ROOT_DIR = Path(__file__).resolve().parent.parent
ENV_FILE = ROOT_DIR / ".env"
INFRA_COMPOSE = ROOT_DIR / "deployments/docker/docker-compose.infra.yml"
LOCAL_COMPOSE = ROOT_DIR / "deployments/docker/docker-compose.services.local.yml"

ALL_SERVICES = [
    "api-gateway",
    "user-service",
    "product-service",
    "order-service",
    "payment-service",
    "notification-service",
    "test-service",
    "web"
]


def run(cmd: list[str], check: bool = True) -> int:
    print(f">>> {' '.join(cmd)}")
    result = subprocess.run(cmd, cwd=ROOT_DIR)
    if check and result.returncode != 0:
        sys.exit(result.returncode)
    return result.returncode


def compose_base(include_infra: bool = True) -> list[str]:
    cmd = ["docker", "compose", "--env-file", str(ENV_FILE)]
    if include_infra:
        cmd += ["-f", str(INFRA_COMPOSE)]
    cmd += ["-f", str(LOCAL_COMPOSE)]
    return cmd


def prune_dangling_images() -> None:
    print(">>> Dọn các dangling images (<none>)...")
    run(["docker", "image", "prune", "-f"], check=False)


def cmd_up(args: argparse.Namespace) -> None:
    services = args.services or ALL_SERVICES
    cmd = compose_base() + ["up", "-d"]
    if not args.no_build:
        cmd.append("--build")
    cmd += services
    run(cmd)


def cmd_down(args: argparse.Namespace) -> None:
    if args.services:
        run(compose_base(include_infra=False) + ["rm", "-sf"] + args.services)
    else:
        run(compose_base(include_infra=False) + ["down"])


def cmd_rebuild(args: argparse.Namespace) -> None:
    services = args.services
    if not services:
        print("Vui lòng chỉ định ít nhất 1 service để rebuild.", file=sys.stderr)
        sys.exit(1)
    run(compose_base() + ["up", "-d", "--build", "--no-deps"] + services)
    prune_dangling_images()


def cmd_clean(args: argparse.Namespace) -> None:
    targets = args.services if args.services else (ALL_SERVICES if args.all else [])
    if targets:
        # Dừng container trước nếu đang chạy để xóa được image
        run(compose_base(include_infra=False) + ["rm", "-sf"] + targets, check=False)
        images = [f"e-commerce-{svc}-local:latest" for svc in targets]
        for img in images:
            print(f">>> Xóa image {img} (nếu tồn tại)...")
            run(["docker", "rmi", "-f", img], check=False)
    prune_dangling_images()


def cmd_ps(_: argparse.Namespace) -> None:
    run(["docker", "ps", "--filter", "name=-local", "--format", "table {{.Names}}\t{{.Image}}\t{{.Status}}\t{{.Ports}}"])


def cmd_logs(args: argparse.Namespace) -> None:
    cmd = ["docker", "logs"]
    if args.follow:
        cmd.append("-f")
    cmd += ["--tail", str(args.tail), f"e-commerce-{args.service}-local"]
    run(cmd)


def main() -> None:
    parser = argparse.ArgumentParser(description="Quản lý Docker services môi trường LOCAL")
    sub = parser.add_subparsers(dest="command", required=True)

    p_up = sub.add_parser("up", help="Build và chạy các local services")
    p_up.add_argument("services", nargs="*", choices=ALL_SERVICES + [[]], help="Danh sách service (mặc định: tất cả)")
    p_up.add_argument("--no-build", action="store_true", help="Không build lại image")
    p_up.set_defaults(func=cmd_up)

    p_down = sub.add_parser("down", help="Dừng các local services")
    p_down.add_argument("services", nargs="*", help="Danh sách service (bỏ trống để tắt hết)")
    p_down.set_defaults(func=cmd_down)

    p_rebuild = sub.add_parser("rebuild", help="Build lại 1 vài service và tự dọn image <none> cũ")
    p_rebuild.add_argument("services", nargs="+", choices=ALL_SERVICES, help="Các service cần rebuild")
    p_rebuild.set_defaults(func=cmd_rebuild)

    p_clean = sub.add_parser("clean", help="Xóa image -local cũ của 1 vài service hoặc dọn dangling images")
    p_clean.add_argument("services", nargs="*", choices=ALL_SERVICES + [[]], help="Các service cần xóa image")
    p_clean.add_argument("--all", action="store_true", help="Xóa toàn bộ image -local")
    p_clean.set_defaults(func=cmd_clean)

    p_ps = sub.add_parser("ps", help="Xem danh sách container -local đang chạy")
    p_ps.set_defaults(func=cmd_ps)

    p_logs = sub.add_parser("logs", help="Xem log của một service -local")
    p_logs.add_argument("service", choices=ALL_SERVICES, help="Tên service")
    p_logs.add_argument("-f", "--follow", action="store_true", help="Theo dõi log real-time")
    p_logs.add_argument("--tail", type=int, default=100, help="Số dòng log cuối (mặc định: 100)")
    p_logs.set_defaults(func=cmd_logs)

    args = parser.parse_args()
    args.func(args)


if __name__ == "__main__":
    main()
