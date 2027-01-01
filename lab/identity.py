"""Generate ephemeral Kind test identities and an isolated TLS certificate. Never print credentials."""
from databases import *
import bcrypt,datetime,ipaddress
from cryptography import x509
from cryptography.hazmat.primitives.asymmetric import ec
from cryptography.hazmat.primitives import hashes,serialization
def bootstrap():
 names=["admin","operator","viewer","limited"]
 data={k:pw()for k in names}
 users={k:dict(Role="viewer" if k=="limited" else k,Hash=bcrypt.hashpw(p.encode(),bcrypt.gensalt(rounds=11)).decode())for k,p in data.items()}
 secret("lab-browser",**data)
 secret("atlas-users",**{"users.json":json.dumps(users)})
 key=ec.generate_private_key(ec.SECP256R1())
 subject=x509.Name([x509.NameAttribute(x509.oid.NameOID.COMMON_NAME,"localhost")])
 now=datetime.datetime.now(datetime.timezone.utc)
 cert=x509.CertificateBuilder().subject_name(subject).issuer_name(subject).public_key(key.public_key()).serial_number(x509.random_serial_number()).not_valid_before(now-datetime.timedelta(minutes=5)).not_valid_after(now+datetime.timedelta(days=30)).add_extension(x509.SubjectAlternativeName([x509.DNSName("localhost"),x509.IPAddress(ipaddress.ip_address("127.0.0.1"))]),critical=False).sign(key,hashes.SHA256())
 secret("atlas-tls",**{"tls.crt":cert.public_bytes(serialization.Encoding.PEM).decode(),"tls.key":key.private_bytes(serialization.Encoding.PEM,serialization.PrivateFormat.PKCS8,serialization.NoEncryption()).decode()})
if __name__=="__main__":bootstrap()
