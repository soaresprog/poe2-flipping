#!/usr/bin/python3 -I
"""Flipping PoE2 — servidor local da janela de oportunidades de flipping (Quasar).

SÓ LEITURA. Não coleta nada por conta própria: quem fala com o poe.ninja é o `poe2-flip`, que já respeita os
limites do site, o cache de 60 min e a trava compartilhada com o `poe2-mercado`. Este servidor só:
  - roda `poe2-flip --propostas 200 --json` (ao abrir com --cache; no botão Atualizar, sem --cache);
  - lê as cotações base do cache dele (~/.local/share/poe2-flip/coleta.json) e as taxas de gold do yaml;
  - serve a página em http://127.0.0.1:8790/.
Nunca cria ordem, compra, vende, clica ou lê o jogo.

Fecha sozinho depois de 20 min sem nenhuma janela aberta (a página consulta o estado a cada 20 s).
"""
from __future__ import annotations

import json
import mimetypes
import os
import shutil
import subprocess
import sys
import threading
import time
from datetime import datetime
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

try:
    import yaml
except ImportError:
    yaml = None

VERSAO = "1.0"
HOME = Path.home()
RAIZ = Path(__file__).resolve().parent
WEB = RAIZ.parent / "web"   # a página fica na raiz do projeto (este é o servidor antigo, em legacy/)
PORTA = int(os.environ.get("POE2_FLIPPING_PORTA") or 8790)
FLIP = os.environ.get("POE2_FLIP") or shutil.which("poe2-flip") or str(HOME / ".local/bin/poe2-flip")
CONFIG_FLIP = HOME / ".config/quasar/poe2-flip.yaml"
CACHE_FLIP = HOME / ".local/share/poe2-flip/coleta.json"
NOTA = HOME / "Documentos/Quasar/PoE2 - Flipping.md"
LIMITE_S = 300          # uma coleta nova leva ~45-70 s; o poe2-flip pode esperar o poe2-mercado (até ~150 s)
OCIOSO_S = 20 * 60
PADRAO_GOLD = {"divine": 800, "chaos": 160, "exalted": 120}


def log(msg):
    print(f"[{datetime.now():%H:%M:%S}] {msg}", file=sys.stderr, flush=True)


class Estado:
    def __init__(self):
        self.trava = threading.Lock()
        self.dados = None            # saída --json do poe2-flip
        self.base = None             # cotações base do cache do poe2-flip
        self.carregado_em = None
        self.atualizando = False
        self.inicio = None
        self.progresso = ""
        self.erro = None
        self.aviso = None            # recado depois do Atualizar (ex.: reaproveitou a coleta recente)
        self.ultimo_pedido = time.time()

    def foto(self):
        with self.trava:
            return {"versao": VERSAO, "dados": self.dados, "base": self.base, "carregado_em": self.carregado_em,
                    "atualizando": self.atualizando, "inicio": self.inicio, "progresso": self.progresso,
                    "erro": self.erro, "aviso": self.aviso, "config": ler_config(), "agora": time.time()}


ESTADO = Estado()


def ler_config():
    """Taxas de gold e farm do poe2-flip.yaml (só para mostrar e montar o passo a passo)."""
    cfg = {"taxa_gold": dict(PADRAO_GOLD), "farm": {"gold_por_hora": 200000, "divine_por_hora": 1.0},
           "fracao_volume": 0.05, "nota": str(NOTA)}
    if yaml and CONFIG_FLIP.exists():
        try:
            y = yaml.safe_load(CONFIG_FLIP.read_text()) or {}
            cfg["taxa_gold"].update({k: float(v) for k, v in (y.get("taxa_gold") or {}).items() if v is not None})
            cfg["farm"].update({k: float(v) for k, v in (y.get("farm") or {}).items() if v is not None})
            cfg["fracao_volume"] = float((y.get("pedido") or {}).get("fracao_volume") or 0.05)
        except Exception as e:
            log(f"não li {CONFIG_FLIP}: {e}")
    return cfg


def ler_base():
    """Cotações base (Chaos e Exalted por Divine) do cache do poe2-flip. Só leitura, sem rede."""
    try:
        c = json.loads(CACHE_FLIP.read_text())
        b = c.get("base") or {}
        return {"chaos_por_divine": (b.get("d_c") or {}).get("rate"),
                "exalted_por_divine": (b.get("d_ex") or {}).get("rate"),
                "exalted_por_chaos": (b.get("c_ex") or {}).get("rate"),
                "ts": c.get("ts"), "parcial": c.get("parcial")}
    except Exception:
        return None


def rodar_flip(so_cache=False, forcar=False):
    """Roda o poe2-flip e guarda a saída. Bloqueia; chame numa thread."""
    args = [FLIP, "--propostas", "200", "--json"]
    if so_cache:
        args.append("--cache")
    elif forcar:
        args.append("--coletar")
    log("rodando " + " ".join(args[1:]))
    try:
        proc = subprocess.Popen(args, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, bufsize=1)
    except OSError as e:
        with ESTADO.trava:
            ESTADO.erro = f"não achei o poe2-flip ({e})"
        return

    def ler_stderr():
        for linha in proc.stderr:
            linha = linha.strip()
            if linha:
                log("poe2-flip: " + linha)
                with ESTADO.trava:
                    ESTADO.progresso = linha.split("] ", 1)[-1]

    # stderr só nesta thread e stdout só aqui embaixo: dois leitores no mesmo cano travavam tudo quando a saída
    # passava de 64 KB (o communicate() disputava o stderr com a thread e o poe2-flip ficava preso escrevendo).
    t = threading.Thread(target=ler_stderr, daemon=True)
    t.start()
    estourou = threading.Event()

    def matar():
        estourou.set()
        proc.kill()

    relogio = threading.Timer(LIMITE_S, matar)
    relogio.daemon = True
    relogio.start()
    try:
        saida = proc.stdout.read()
        proc.wait()
    finally:
        relogio.cancel()
    t.join(timeout=2)
    erro = None
    if estourou.is_set():
        erro = f"o poe2-flip passou de {LIMITE_S // 60} minutos e foi interrompido. Os dados antigos continuam na tela."
    dados = None
    if not erro:
        try:
            dados = json.loads(saida)
        except Exception:
            erro = "o poe2-flip respondeu algo que não entendi. Rode `poe2-flip --propostas` no terminal para ver."
    if dados is not None and not dados.get("rotas") and proc.returncode:
        erro = dados.get("texto") or "o poe2-flip falhou."
        dados = None
    with ESTADO.trava:
        if dados is not None:
            ESTADO.dados = dados
            ESTADO.base = ler_base()
            ESTADO.carregado_em = time.time()
            ESTADO.erro = None
            if not so_cache and dados.get("origem") == "cache":
                ESTADO.aviso = ("Os dados guardados ainda tinham menos de 1 hora, então foram reaproveitados: o poe.ninja "
                                "só muda cerca de 1 vez por hora, e pedir de novo só gastaria o limite do site. "
                                "Tente de novo mais tarde para uma coleta nova.")
        else:
            ESTADO.erro = erro
    log(f"poe2-flip terminou: {len((dados or {}).get('rotas') or [])} rotas" + (f"; erro: {erro}" if erro else ""))


def atualizar(so_cache=False, forcar=False):
    with ESTADO.trava:
        if ESTADO.atualizando:
            return False
        ESTADO.atualizando, ESTADO.inicio, ESTADO.progresso, ESTADO.aviso = True, time.time(), "", None

    def tarefa():
        try:
            rodar_flip(so_cache=so_cache, forcar=forcar)
            if so_cache and ESTADO.dados is None:      # ainda não havia coleta guardada: faz uma
                with ESTADO.trava:
                    ESTADO.erro = None
                rodar_flip()
        finally:
            with ESTADO.trava:
                ESTADO.atualizando, ESTADO.progresso = False, ""

    threading.Thread(target=tarefa, daemon=True).start()
    return True


class Pedido(BaseHTTPRequestHandler):
    server_version = "poe2-flipping"

    def log_message(self, fmt, *a):
        pass

    def _json(self, obj, codigo=200):
        corpo = json.dumps(obj, ensure_ascii=False, default=str).encode()
        self.send_response(codigo)
        self.send_header("Content-Type", "application/json; charset=utf-8")
        self.send_header("Cache-Control", "no-store")
        self.send_header("Content-Length", str(len(corpo)))
        self.end_headers()
        self.wfile.write(corpo)

    def do_GET(self):
        ESTADO.ultimo_pedido = time.time()
        caminho = self.path.split("?", 1)[0]
        if caminho == "/api/estado":
            return self._json(ESTADO.foto())
        if caminho == "/api/saude":
            return self._json({"ok": True, "app": "poe2-flipping", "versao": VERSAO})
        if caminho == "/":
            caminho = "/index.html"
        arq = (WEB / caminho.lstrip("/")).resolve()
        if WEB not in arq.parents or not arq.is_file():
            return self._json({"erro": "não encontrado"}, 404)
        corpo = arq.read_bytes()
        tipo = mimetypes.guess_type(arq.name)[0] or "application/octet-stream"
        if tipo.startswith("text/") or tipo.endswith("javascript"):
            tipo += "; charset=utf-8"
        self.send_response(200)
        self.send_header("Content-Type", tipo)
        self.send_header("Cache-Control", "no-cache")
        self.send_header("Content-Length", str(len(corpo)))
        self.end_headers()
        self.wfile.write(corpo)

    def do_POST(self):
        ESTADO.ultimo_pedido = time.time()
        # Só a própria página pode pedir (cabeçalho próprio: outro site não consegue mandar sem CORS).
        if self.headers.get("X-Poe2-Flipping") != "1":
            return self._json({"erro": "pedido recusado"}, 403)
        if self.path == "/api/atualizar":
            try:
                corpo = json.loads(self.rfile.read(int(self.headers.get("Content-Length") or 0) or 0) or b"{}")
            except Exception:
                corpo = {}
            iniciou = atualizar(forcar=bool(corpo.get("forcar")))
            return self._json({"iniciou": iniciou, "atualizando": True}, 202)
        return self._json({"erro": "não encontrado"}, 404)


def vigia_ocioso(srv):
    while True:
        time.sleep(30)
        if not ESTADO.atualizando and time.time() - ESTADO.ultimo_pedido > OCIOSO_S:
            log("nenhuma janela aberta há 20 min; fechando")
            srv.shutdown()
            return


def main():
    mimetypes.add_type("text/javascript", ".js")
    mimetypes.add_type("font/ttf", ".ttf")
    try:
        srv = ThreadingHTTPServer(("127.0.0.1", PORTA), Pedido)
    except OSError as e:
        log(f"porta {PORTA} ocupada ({e}); o servidor já deve estar rodando")
        sys.exit(1)
    srv.daemon_threads = True
    log(f"Flipping PoE2 em http://127.0.0.1:{PORTA}/ (poe2-flip: {FLIP})")
    atualizar(so_cache=True)
    threading.Thread(target=vigia_ocioso, args=(srv,), daemon=True).start()
    try:
        srv.serve_forever()
    except KeyboardInterrupt:
        pass


if __name__ == "__main__":
    main()
