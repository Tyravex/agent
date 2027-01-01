#!/usr/bin/python3
"""Pin gameplay to its panel allocation and keep Clusterio's RCON on loopback."""
import os,re,sys
arguments=sys.argv[1:];expected=os.environ.get('TYRAVEX_GAME_HOST_PORT','')
def reject():
 print('CLUSTERIO_FACTORIO_PORT_INVALID',file=sys.stderr);raise SystemExit(1)
if not re.fullmatch(r'[0-9]{4,5}',expected) or not 1024<=int(expected)<=65534:reject()
if '--port' in arguments:
 if arguments.count('--port')!=1:reject()
 index=arguments.index('--port')
 if index+1>=len(arguments) or arguments[index+1]!=expected:reject()
elif '--start-server' in arguments or '--start-server-load-latest' in arguments:reject()
for option in ('--rcon-bind','--bind'):
 while option in arguments:
  index=arguments.index(option)
  if index+1>=len(arguments):reject()
  del arguments[index:index+2]
if '--rcon-port' in arguments:
 index=arguments.index('--rcon-port')
 if arguments.count('--rcon-port')!=1 or index+1>=len(arguments) or not re.fullmatch(r'[0-9]{1,5}',arguments[index+1]) or not 1<=int(arguments[index+1])<=65535:reject()
 rcon=arguments[index+1];del arguments[index:index+2];arguments+=['--rcon-bind','127.0.0.1:'+rcon]
if '--port' in arguments:arguments+=['--bind','0.0.0.0']
binary='/opt/tyravex/clusterio/factorio/bin/x64/factorio-native'
os.execv(binary,[binary,*arguments])
