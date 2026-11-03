import sys, json
sys.stdout.write(json.dumps({"v":1,"type":"ready","id":"r1","payload":{"plugin":"_echo-py","version":"0.1.0"}})+"\n")
sys.stdout.flush()
for line in sys.stdin:
    line=line.strip()
    if not line:
        continue
    try:
        m=json.loads(line)
    except Exception:
        continue
    t=m.get("type")
    if t=="event":
        sys.stdout.write(json.dumps({"v":1,"type":"action","id":m.get("id",""),"payload":{"action":"echo"}})+"\n")
        sys.stdout.flush()
    elif t=="ping":
        sys.stdout.write(json.dumps({"v":1,"type":"pong","id":m.get("id","")})+"\n")
        sys.stdout.flush()
    elif t=="shutdown":
        break
