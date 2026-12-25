/^[[:space:]]*4100 call ft2_hydro2\(/ {
    convolutions++
    print "    4100 block"
    print "      integer trace_unit"
    print "      open(newunit=trace_unit, file=trim(m_th%fn)//'.stark.dat', position='append')"
    print "      write(trace_unit, '(4es26.17e3)') az(i), dld, m_hyn(i), turbul_vt(i)"
    print "      write(trace_unit, '(es26.17e3)') lv(1:m_jmax)"
    print "      close(trace_unit)"
    print "    end block"
    sub(/4100 /, "     ")
}
/^[[:space:]]*call ameru\(\)[[:space:]]*$/ {
    matches++
    print "    block"
    print "      integer trace_unit, layer, wave"
    print "      open(newunit=trace_unit, file=trim(m_th%fn)//'.ameru.dat', status='replace')"
    print "      write(trace_unit, *) modele%ntot, m_jmax, m_th%na, m_th%nb"
    print "      write(trace_unit, '(3es26.17e3)') m_th%clam, m_th%kiex, m_th%c1"
    print "      write(trace_unit, '(es26.17e3)') (m_dlam(wave), wave=1,m_jmax)"
    print "      write(trace_unit, '(es26.17e3)') ((m_al(wave,layer), wave=1,m_jmax), layer=1,modele%ntot)"
    print
    print "      write(trace_unit, '(es26.17e3)') ((m_tau(wave,layer), wave=1,m_jmax), layer=1,modele%ntot)"
    print "      close(trace_unit)"
    print "    end block"
    next
}
{ print }
/^[[:space:]]*call fluxis\(fl,fc\)[[:space:]]*$/ {
    fluxes++
    print "    block"
    print "      integer trace_unit, layer, wave"
    print "      open(newunit=trace_unit, file=trim(m_th%fn)//'.flux.dat', status='replace')"
    print "      write(trace_unit, '(es26.17e3)') (m_kc(layer), layer=1,modele%ntot)"
    print "      write(trace_unit, '(es26.17e3)') (m_tauc(layer), layer=1,modele%ntot)"
    print "      write(trace_unit, '(es26.17e3)') fc, (fl(wave), wave=1,m_jmax)"
    print "      close(trace_unit)"
    print "    end block"
}
END { if (matches != 1 || convolutions != 1 || fluxes != 1) exit 1 }
