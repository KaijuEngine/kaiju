import test from 'node:test';
import assert from 'node:assert/strict';
import {CDP} from './browser.mjs';
class Socket extends EventTarget {sent=[];send(raw){this.sent.push(JSON.parse(raw));} reply(v){this.dispatchEvent(new MessageEvent('message',{data:JSON.stringify(v)}));}}
test('CDP responses match request IDs, not arrival order',async()=>{const s=new Socket(),c=new CDP(s);const a=c.call('A'),b=c.call('B');s.reply({id:2,result:{value:'second'}});s.reply({id:1,result:{value:'first'}});assert.deepEqual(await a,{value:'first'});assert.deepEqual(await b,{value:'second'});});
